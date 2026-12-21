/*
 * PC remote mode: the app is started over RPC (USB or Bluetooth) with the
 * argument "RPC" and then acts as a plain NFC-V reader/writer. All decoding
 * and editing happens on the PC. See opt_app.h for the byte protocol.
 */
#include "opt_app.h"
#include "opt_i18n.h"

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

/* How long the Flipper waits for the PC to answer a request made on it. */
#define REMOTE_ANSWER_MS 10000
/* How long an outcome stays on screen before the menu returns. */
#define REMOTE_RESULT_MS 3000

static void remote_set_status(OptApp* app, const char* status) {
    app->remote_result = false;
    strlcpy(app->remote_status, status, sizeof(app->remote_status));
    popup_set_text(app->popup, app->remote_status, 64, 24, AlignCenter, AlignTop);
    if(app->remote_menu) {
        app->remote_menu = false;
        view_dispatcher_switch_to_view(app->vd, OptViewPopup);
    }
}

static void remote_set_result(OptApp* app, const char* status) {
    remote_set_status(app, status);
    app->remote_result = true;
    furi_timer_start(app->remote_timer, furi_ms_to_ticks(REMOTE_RESULT_MS));
}

static void remote_timer_cb(void* ctx) {
    OptApp* app = ctx;
    view_dispatcher_send_custom_event(app->vd, OptEvRemoteTimeout);
}

static void remote_menu_cb(void* ctx, uint32_t index) {
    OptApp* app = ctx;
    view_dispatcher_send_custom_event(
        app->vd, index == 0 ? OptEvRemoteMenuRead : OptEvRemoteMenuWrite);
}

static void remote_show_menu(OptApp* app) {
    furi_timer_stop(app->remote_timer);
    submenu_reset(app->submenu);
    submenu_set_header(app->submenu, opt_tr(S_PcHeader));
    submenu_add_item(app->submenu, opt_tr(S_PcMenuRead), 0, remote_menu_cb, app);
    submenu_add_item(app->submenu, opt_tr(S_PcMenuWrite), 1, remote_menu_cb, app);
    app->remote_menu = true;
    view_dispatcher_switch_to_view(app->vd, OptViewSubmenu);
}

/* Tells the PC that the user wants a read/write and waits for its answer. */
static void remote_request(OptApp* app, uint8_t type) {
    remote_send(app, type, NULL, 0);
    remote_set_status(app, opt_tr(S_PcWaitPc));
    furi_timer_start(app->remote_timer, furi_ms_to_ticks(REMOTE_ANSWER_MS));
}

/* Warning before a write started on the Flipper; "No" is the default: Back
 * and the left button both mean No. */
static bool remote_confirm_write(OptApp* app) {
    DialogMessage* m = dialog_message_alloc();
    dialog_message_set_header(m, opt_tr(S_PcAskHeader), 64, 0, AlignCenter, AlignTop);
    dialog_message_set_text(m, opt_tr(S_PcAskText), 64, 32, AlignCenter, AlignCenter);
    dialog_message_set_buttons(m, opt_tr(S_PcNo), NULL, opt_tr(S_PcYes));
    DialogMessageButton r = dialog_message_show(app->dialogs, m);
    dialog_message_free(m);
    return r == DialogMessageButtonRight;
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
    app->remote_timer = furi_timer_alloc(remote_timer_cb, FuriTimerTypeOnce, app);
    rpc_system_app_set_callback(app->rpc, rpc_cb, app);
    rpc_system_app_send_started(app->rpc);
    return true;
}

void opt_remote_detach(OptApp* app) {
    if(app->remote_timer) {
        furi_timer_free(app->remote_timer);
        app->remote_timer = NULL;
    }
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
    /* the PC answered (or went on); stop waiting for it */
    furi_timer_stop(app->remote_timer);
    if(cmd == 0x05) { /* REJECT: the PC refuses what was asked on the Flipper */
        char text[sizeof(app->remote_status)];
        size_t n = arg_len < sizeof(text) - 1 ? arg_len : sizeof(text) - 1;
        memcpy(text, arg, n);
        text[n] = 0;
        remote_set_result(app, text);
        return;
    }
    /* any new command cancels a running poller */
    if(app->poller) {
        opt_nfc_stop(app);
        notification_message(app->notifications, &sequence_blink_stop);
    }
    if(cmd == 0x03) { /* CANCEL */
        remote_set_result(app, opt_tr(S_PcCancelled));
        remote_send_text(app, 0x90, "cancelled");
        return;
    }
    if(cmd == 0x01) { /* READ */
        remote_set_status(app, opt_tr(S_PcRead));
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
        remote_set_status(app, opt_tr(S_PcWrite));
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
    popup_set_header(p, opt_tr(S_PcHeader), 64, 4, AlignCenter, AlignTop);
    remote_show_menu(app);
}

bool opt_scene_remote_on_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type == SceneManagerEventTypeBack) {
        if(app->remote_menu) {
            if(opt_app_confirm_exit(app)) view_dispatcher_stop(app->vd);
        } else {
            /* from a popup back to the menu; a read/write the PC is waiting
             * for is ended, so the PC does not wait for its timeout */
            bool pc_waits = app->poller != NULL;
            opt_nfc_stop(app);
            notification_message(app->notifications, &sequence_blink_stop);
            app->remote_raw = false;
            if(pc_waits) remote_send_text(app, 0xE0, "cancelled on the Flipper");
            remote_show_menu(app);
        }
        return true;
    }
    if(ev.type != SceneManagerEventTypeCustom) return false;
    switch(ev.event) {
    case OptEvRemoteMenuRead: remote_request(app, 0x85); break;
    case OptEvRemoteMenuWrite:
        if(remote_confirm_write(app)) remote_request(app, 0x86);
        break;
    case OptEvRemoteTimeout:
        if(app->poller) break; /* queued before a newer read/write began */
        if(app->remote_result)
            remote_show_menu(app);
        else
            remote_set_result(app, opt_tr(S_PcNoAnswer));
        break;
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
        remote_set_result(app, opt_tr(S_PcTagRead));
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
            remote_set_result(app, opt_tr(S_PcWriteOk));
        } else {
            remote_send_text(app, 0xE0, app->result_msg);
            remote_set_result(app, opt_tr(S_PcWriteFailed));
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
    if(app->remote_timer) furi_timer_stop(app->remote_timer);
    notification_message(app->notifications, &sequence_blink_stop);
    submenu_reset(app->submenu);
    popup_reset(app->popup);
}
