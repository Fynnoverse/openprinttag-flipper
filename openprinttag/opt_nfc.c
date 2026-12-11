/*
 * NFC-V (ISO15693) access via the firmware poller.
 * The poller activates the tag and reads all blocks itself, so when the
 * Ready event arrives the whole memory dump is already available.
 * Writing uses a hand built WRITE SINGLE BLOCK frame, because
 * iso15693_3_poller_write_block() is not exported by Momentum mntm-012.
 */
#include "opt_app.h"
#include <nfc/protocols/iso15693_3/iso15693_3.h>
#include <nfc/protocols/iso15693_3/iso15693_3_poller.h>
#include <toolbox/bit_buffer.h>
#include <toolbox/simple_array.h>

#define TAG "OptNfc"

#define ISO15693_FLAGS_HIGH_RATE  0x02
#define ISO15693_CMD_WRITE_BLOCK  0x21
#define ISO15693_CMD_READ_BLOCK   0x20
#define WRITE_FWT_FC              271200 /* ~20 ms */
#define WRITE_RETRIES             3

static Iso15693_3Error
    opt_write_block(Iso15693_3Poller* p, uint8_t blk, const uint8_t* d, uint8_t bs, uint8_t* tag_err) {
    BitBuffer* tx = bit_buffer_alloc(8 + bs);
    BitBuffer* rx = bit_buffer_alloc(16);
    bit_buffer_append_byte(tx, ISO15693_FLAGS_HIGH_RATE);
    bit_buffer_append_byte(tx, ISO15693_CMD_WRITE_BLOCK);
    bit_buffer_append_byte(tx, blk);
    bit_buffer_append_bytes(tx, d, bs);
    *tag_err = 0;
    Iso15693_3Error e = iso15693_3_poller_send_frame(p, tx, rx, WRITE_FWT_FC);
    if(e == Iso15693_3ErrorNone) {
        if(bit_buffer_get_size_bytes(rx) < 1) {
            e = Iso15693_3ErrorBufferEmpty;
        } else if(bit_buffer_get_byte(rx, 0) & 0x01) {
            if(bit_buffer_get_size_bytes(rx) > 1) *tag_err = bit_buffer_get_byte(rx, 1);
            e = Iso15693_3ErrorInternal;
        }
    }
    bit_buffer_free(tx);
    bit_buffer_free(rx);
    return e;
}

static void copy_card(OptApp* app, const Iso15693_3Data* card) {
    uint8_t bs = card->system_info.block_size;
    uint16_t bc = card->system_info.block_count;
    size_t total = (size_t)bs * bc;
    const uint8_t* data = simple_array_cget_data(card->block_data);
    size_t avail = simple_array_get_count(card->block_data);
    if(total > avail) total = avail;
    if(total > OPT_MAX_MEM) total = OPT_MAX_MEM;
    memcpy(app->rx_mem, data, total);
    app->rx_len = total;
    memcpy(app->rx_uid, card->uid, 8);
    app->rx_block_count = bc;
    app->rx_block_size = bs;
}

static NfcCommand read_cb(NfcGenericEvent event, void* ctx) {
    OptApp* app = ctx;
    const Iso15693_3PollerEvent* ev = (const Iso15693_3PollerEvent*)event.event_data;
    if(ev->type != Iso15693_3PollerEventTypeReady) return NfcCommandContinue;
    const Iso15693_3Data* card = (const Iso15693_3Data*)nfc_poller_get_data(app->poller);
    copy_card(app, card);
    view_dispatcher_send_custom_event(app->vd, OptEvTagRead);
    return NfcCommandStop;
}

static bool do_write(OptApp* app, Iso15693_3Poller* poller, const Iso15693_3Data* card) {
    char* msg = app->result_msg;
    const size_t msz = sizeof(app->result_msg);
    uint8_t bs = card->system_info.block_size;
    uint16_t bc = card->system_info.block_count;
    if(bs == 0 || bs > 32 || bc == 0) {
        snprintf(msg, msz, "Unsupported tag geometry\n(%u blocks x %u B)", bc, bs);
        return false;
    }
    if((size_t)bc * bs > OPT_MAX_MEM) bc = OPT_MAX_MEM / bs;
    if(bc > 256) bc = 256;
    size_t total = (size_t)bc * bs;
    const uint8_t* cur = simple_array_cget_data(card->block_data);
    if(simple_array_get_count(card->block_data) < total) {
        snprintf(msg, msz, "Could not read tag memory");
        return false;
    }
    memcpy(app->wbuf, cur, total);
    memcpy(app->rx_uid, card->uid, 8);

    OptLayout lay = {0};
    bool formatted = false;
    bool uuid_dropped = false;
    bool aux_skipped = false;

    if(app->remote_raw) {
        /* PC remote mode: the PC sends the complete target image */
        if(app->remote_check_uid && memcmp(app->remote_uid, card->uid, 8) != 0) {
            snprintf(msg, msz, "Different tag (UID mismatch)");
            return false;
        }
        size_t n = app->remote_len < total ? app->remote_len : total;
        n -= n % bs;
        memcpy(app->wbuf, app->remote_img, n);
    } else {

    /* Keep the existing OpenPrintTag layout, or format the tag */
    if(opt_layout_parse(app->wbuf, total, &lay) != OptLayoutOk) {
        size_t usable = opt_usable_size(bc, bs);
        if(!opt_layout_init(app->wbuf, usable, bs, &lay)) {
            snprintf(msg, msz, "Tag too small (%u B)", (unsigned)total);
            return false;
        }
        formatted = true;
    }

    /* instance_uuid belongs to the physical tag: drop it when cloning */
    if(app->have_uid && memcmp(app->uid, card->uid, 8) != 0 && opt_section_get(&app->main, 0)) {
        opt_section_remove(&app->main, 0);
        uuid_dropped = true;
    }

    if(!opt_write_section(app->wbuf, lay.main_off, lay.main_size, &app->main)) {
        snprintf(msg, msz, "Main data too big for\nregion (%u B).", (unsigned)lay.main_size);
        return false;
    }
    if(lay.has_aux) {
        if(!opt_write_section(app->wbuf, lay.aux_off, lay.aux_size, &app->aux)) {
            snprintf(msg, msz, "Aux data too big for\nregion (%u B).", (unsigned)lay.aux_size);
            return false;
        }
    } else if(app->aux.count) {
        aux_skipped = true;
    }
    } /* end of section mode */

    /* ICODE SLIX2: never touch the counter block */
    if(bs == 4 && bc == 80) memcpy(app->wbuf + 79 * 4, cur + 79 * 4, 4);

    unsigned written = 0;
    for(uint16_t i = 0; i < bc; i++) {
        const uint8_t* want = app->wbuf + (size_t)i * bs;
        if(memcmp(want, cur + (size_t)i * bs, bs) == 0) continue;
        if(iso15693_3_is_block_locked(card, (uint8_t)i)) {
            snprintf(msg, msz, "Block %u is locked.\nNothing more written.", i);
            return false;
        }
        Iso15693_3Error err = Iso15693_3ErrorNone;
        uint8_t tag_err = 0;
        for(int r = 0; r < WRITE_RETRIES; r++) {
            err = opt_write_block(poller, (uint8_t)i, want, bs, &tag_err);
            if(err == Iso15693_3ErrorNone || tag_err) break;
        }
        if(err != Iso15693_3ErrorNone) {
            if(tag_err)
                snprintf(
                    msg,
                    msz,
                    "Write block %u failed\ntag error 0x%02X\n(locked/password?)",
                    i,
                    tag_err);
            else
                snprintf(msg, msz, "Write block %u failed\n(err %d). Hold tag still.", i, err);
            return false;
        }
        /* verify */
        uint8_t check[32];
        if(iso15693_3_poller_read_block(poller, check, (uint8_t)i, bs) != Iso15693_3ErrorNone ||
           memcmp(check, want, bs) != 0) {
            snprintf(msg, msz, "Verify of block %u failed", i);
            return false;
        }
        written++;
    }

    app->written_blocks = written;
    if(!app->remote_raw) {
        /* the tag now holds our image */
        memcpy(app->mem, app->wbuf, total);
        app->mem_len = total;
        app->layout = lay;
        app->have_image = true;
        memcpy(app->uid, card->uid, 8);
        app->have_uid = true;
        app->block_count = bc;
        app->block_size = bs;
    }

    size_t o = 0;
    if(written)
        o += snprintf(msg + o, msz - o, "%u block(s) written\nand verified.", written);
    else
        o += snprintf(msg + o, msz - o, "Tag already up to date.");
    if(formatted && o < msz) o += snprintf(msg + o, msz - o, "\nTag was formatted.");
    if(uuid_dropped && o < msz) o += snprintf(msg + o, msz - o, "\nInstance UUID removed.");
    if(aux_skipped && o < msz) snprintf(msg + o, msz - o, "\nNo aux region: aux skipped");
    return true;
}

static NfcCommand write_cb(NfcGenericEvent event, void* ctx) {
    OptApp* app = ctx;
    const Iso15693_3PollerEvent* ev = (const Iso15693_3PollerEvent*)event.event_data;
    if(ev->type != Iso15693_3PollerEventTypeReady) return NfcCommandContinue;
    Iso15693_3Poller* poller = (Iso15693_3Poller*)event.instance;
    const Iso15693_3Data* card = (const Iso15693_3Data*)nfc_poller_get_data(app->poller);
    app->write_ok = do_write(app, poller, card);
    view_dispatcher_send_custom_event(app->vd, OptEvTagWritten);
    return NfcCommandStop;
}

void opt_nfc_start_read(OptApp* app) {
    furi_assert(!app->poller);
    app->poller = nfc_poller_alloc(app->nfc, NfcProtocolIso15693_3);
    nfc_poller_start(app->poller, read_cb, app);
}

void opt_nfc_start_write(OptApp* app) {
    furi_assert(!app->poller);
    app->write_ok = false;
    app->poller = nfc_poller_alloc(app->nfc, NfcProtocolIso15693_3);
    nfc_poller_start(app->poller, write_cb, app);
}

void opt_nfc_stop(OptApp* app) {
    if(app->poller) {
        nfc_poller_stop(app->poller);
        nfc_poller_free(app->poller);
        app->poller = NULL;
    }
}
