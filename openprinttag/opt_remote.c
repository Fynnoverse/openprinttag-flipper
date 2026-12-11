/*
 * PC remote mode: the app is started over RPC (USB or Bluetooth) with the
 * argument "RPC" and then acts as a plain NFC-V reader/writer. All decoding
 * and editing happens on the PC. See opt_app.h for the byte protocol.
 */
#include "opt_app.h"

#define TAG "OptRemote"

static void remote_send(OptApp* app, uint8_t type, const uint8_t* data, size_t len) {
    if(!app->rpc) return;
    if(len > sizeof(app->rpc_tx) - 1) len = sizeof(app->rpc_tx) - 1;
    app->rpc_tx[0] = type;
    if(len) memcpy(app->rpc_tx + 1, data, len);
    rpc_system_app_exchange_data(app->rpc, app->rpc_tx, len + 1);
}

static void remote_send_text(OptApp* app, uint8_t type, const char* text) {
    remote_send(app, type, (const uint8_t*)text, strlen(text));
}

static void remote_set_status(OptApp* app, const char* status) {
    strlcpy(app->remote_status, status, sizeof(app->remote_status));
    popup_set_text(app->popup, app->remote_status, 64, 24, AlignCenter, AlignTop);
}

static void rpc_cb(const RpcAppSystemEvent* event, void* ctx) {
    OptApp* app = ctx;
    switch(event->type) {
    case RpcAppEventTypeSessionClose:
        rpc_system_app_set_callback(app->rpc, NULL, NULL);
        app->rpc = NULL;
        view_dispatcher_send_custom_event(app->vd, OptEvRpcExit);
        break;
    case RpcAppEventTypeAppExit:
        rpc_system_app_confirm(app->rpc, true);
        view_dispatcher_send_custom_event(app->vd, OptEvRpcExit);
        break;
    case RpcAppEventTypeDataExchange: {
        size_t n = event->data.bytes.size;
        if(n > sizeof(app->rpc_rx)) n = sizeof(app->rpc_rx);
        if(n && event->data.bytes.ptr) memcpy(app->rpc_rx, event->data.bytes.ptr, n);
        app->rpc_rx_len = n;
        rpc_system_app_confirm(app->rpc, true);
        view_dispatcher_send_custom_event(app->vd, OptEvRpcData);
        break;
    }
    default:
        rpc_system_app_confirm(app->rpc, false);
        break;
    }
}

bool opt_remote_attach(OptApp* app, const char* args) {
    unsigned long ptr = 0;
    if(!args || sscanf(args, "RPC %lX", &ptr) != 1 || !ptr) return false;
    app->rpc = (RpcAppSystem*)ptr;
    rpc_system_app_set_callback(app->rpc, rpc_cb, app);
    rpc_system_app_send_started(app->rpc);
    return true;
}

void opt_remote_detach(OptApp* app) {
    if(app->rpc) {
        rpc_system_app_send_exited(app->rpc);
        rpc_system_app_set_callback(app->rpc, NULL, NULL);
        app->rpc = NULL;
    }
}

static void handle_command(OptApp* app) {
    if(app->rpc_rx_len < 1) return;
    uint8_t cmd = app->rpc_rx[0];
    const uint8_t* arg = app->rpc_rx + 1;
    size_t arg_len = app->rpc_rx_len - 1;

    if(cmd == 0x04) { /* PING */
        uint8_t v = OPT_REMOTE_VERSION;
        remote_send(app, 0x84, &v, 1);
        return;
    }
    /* any new command cancels a running poller */
    if(app->poller) {
        opt_nfc_stop(app);
        notification_message(app->notifications, &sequence_blink_stop);
    }
    if(cmd == 0x03) { /* CANCEL */
        remote_set_status(app, "Cancelled.\nWaiting for PC...");
        remote_send_text(app, 0x90, "cancelled");
        return;
    }
    if(cmd == 0x01) { /* READ */
        remote_set_status(app, "READ\nHold tag to the back");
        notification_message(app->notifications, &sequence_blink_start_cyan);
        remote_send_text(app, 0x90, "waiting for tag");
        opt_nfc_start_read(app);
        return;
    }
    if(cmd == 0x02) { /* WRITE */
        if(arg_len < 9 + 4) {
            remote_send_text(app, 0xE0, "WRITE: image missing");
            return;
        }
        app->remote_check_uid = arg[0] & 0x01;
        memcpy(app->remote_uid, arg + 1, 8);
        app->remote_len = arg_len - 9;
        if(app->remote_len > OPT_MAX_MEM) app->remote_len = OPT_MAX_MEM;
        memcpy(app->remote_img, arg + 9, app->remote_len);
        app->remote_raw = true;
        remote_set_status(app, "WRITE\nHold tag to the back");
        notification_message(app->notifications, &sequence_blink_start_magenta);
        remote_send_text(app, 0x90, "waiting for tag");
        opt_nfc_start_write(app);
        return;
    }
    remote_send_text(app, 0xE0, "unknown command");
}

void opt_scene_remote_on_enter(void* ctx) {
    OptApp* app = ctx;
    Popup* p = app->popup;
    popup_reset(p);
    popup_set_header(p, "OpenPrintTag PC mode", 64, 4, AlignCenter, AlignTop);
    remote_set_status(app, "Connected to PC.\nWaiting for commands...");
    view_dispatcher_switch_to_view(app->vd, OptViewPopup);
}

bool opt_scene_remote_on_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type == SceneManagerEventTypeBack) {
        view_dispatcher_stop(app->vd);
        return true;
    }
    if(ev.type != SceneManagerEventTypeCustom) return false;
    switch(ev.event) {
    case OptEvRpcData: handle_command(app); break;
    case OptEvRpcExit: view_dispatcher_stop(app->vd); break;
    case OptEvTagRead: {
        opt_nfc_stop(app);
        notification_message(app->notifications, &sequence_blink_stop);
        notification_message(app->notifications, &sequence_success);
        uint8_t* b = app->wbuf; /* scratch */
        memcpy(b, app->rx_uid, 8);
        b[8] = app->rx_block_count & 0xFF;
        b[9] = app->rx_block_count >> 8;
        b[10] = app->rx_block_size;
        size_t n = app->rx_len;
        if(n > OPT_MAX_MEM - 11) n = OPT_MAX_MEM - 11;
        memcpy(b + 11, app->rx_mem, n);
        remote_send(app, 0x81, b, 11 + n);
        remote_set_status(app, "Tag read, sent to PC.\nWaiting for commands...");
        break;
    }
    case OptEvTagWritten: {
        opt_nfc_stop(app);
        notification_message(app->notifications, &sequence_blink_stop);
        notification_message(
            app->notifications, app->write_ok ? &sequence_success : &sequence_error);
        app->remote_raw = false;
        if(app->write_ok) {
            uint8_t* b = app->wbuf;
            memcpy(b, app->rx_uid, 8);
            b[8] = app->written_blocks & 0xFF;
            b[9] = (app->written_blocks >> 8) & 0xFF;
            size_t n = strlen(app->result_msg);
            memcpy(b + 10, app->result_msg, n);
            remote_send(app, 0x82, b, 10 + n);
            remote_set_status(app, "Write OK.\nWaiting for commands...");
        } else {
            remote_send_text(app, 0xE0, app->result_msg);
            remote_set_status(app, "Write FAILED.\nWaiting for commands...");
        }
        break;
    }
    default: return false;
    }
    return true;
}

void opt_scene_remote_on_exit(void* ctx) {
    OptApp* app = ctx;
    opt_nfc_stop(app);
    notification_message(app->notifications, &sequence_blink_stop);
    popup_reset(app->popup);
}
