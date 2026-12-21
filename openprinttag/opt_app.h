#pragma once

#include <furi.h>
#include <gui/gui.h>
#include <gui/view_dispatcher.h>
#include <gui/scene_manager.h>
#include <gui/modules/submenu.h>
#include <gui/modules/popup.h>
#include <gui/modules/text_box.h>
#include <gui/modules/text_input.h>
#include <gui/modules/number_input.h>
#include <gui/modules/byte_input.h>
#include <gui/modules/variable_item_list.h>
#include <dialogs/dialogs.h>
#include <notification/notification_messages.h>
#include <nfc/nfc.h>
#include <nfc/nfc_poller.h>
#include <rpc/rpc_app.h>

#include "opt_core.h"
#include "opt_fields.h"

#define OPT_APP_FOLDER EXT_PATH("apps_data/openprinttag")
#define OPT_FILE_EXT   ".opt"

typedef enum {
    OptViewSubmenu,
    OptViewPopup,
    OptViewTextBox,
    OptViewTextInput,
    OptViewNumberInput,
    OptViewByteInput,
    OptViewVarList,
} OptViewId;

typedef enum {
    OptEvTagRead = 0x10000,
    OptEvTagWritten,
    OptEvNumberDone,
    OptEvTextDone,
    OptEvBytesDone,
    OptEvRpcData,
    OptEvRpcExit,
    OptEvRemoteMenuRead,
    OptEvRemoteMenuWrite,
    OptEvRemoteTimeout,
} OptCustomEvent;

/* PC remote protocol (payload of RPC DataExchange messages)
 * PC -> Flipper:
 *   0x01 READ
 *   0x02 WRITE  flags(1: bit0 = check UID) uid(8) image(n)
 *   0x03 CANCEL
 *   0x04 PING
 *   0x05 REJECT text     the PC refuses a request made on the Flipper (shown there)
 * Flipper -> PC:
 *   0x81 READ_OK   uid(8) block_count(2, LE) block_size(1) memory(n)
 *   0x82 WRITE_OK  uid(8) written_blocks(2, LE) message(text)
 *   0x84 PONG      protocol_version(1)
 *   0x85 REQUEST_READ   "Read tag" was picked on the Flipper: the PC runs its
 *                       normal READ, as if its own read button was pressed
 *   0x86 REQUEST_WRITE  "Write tag" was picked and the warning confirmed on the
 *                       Flipper: the PC answers with WRITE or REJECT
 *   0x90 STATUS    text
 *   0xE0 ERROR     text
 * The requests are version 2; an older PC software ignores them and the
 * Flipper tells the user that the PC did not answer.
 */
#define OPT_REMOTE_VERSION 2

typedef enum {
    OptTextModeField,
    OptTextModeFilename,
} OptTextMode;

typedef enum {
    OptSceneStart,
    OptSceneRead,
    OptSceneWrite,
    OptSceneView,
    OptSceneFields,
    OptSceneFieldAction,
    OptSceneEditNumber,
    OptSceneEditText,
    OptSceneEditBytes,
    OptSceneEditEnum,
    OptSceneEditTags,
    OptSceneResult,
    OptSceneRemote,
    OptSceneCount,
} OptScene;

typedef struct {
    Gui* gui;
    ViewDispatcher* vd;
    SceneManager* sm;
    NotificationApp* notifications;
    DialogsApp* dialogs;

    Submenu* submenu;
    Popup* popup;
    TextBox* text_box;
    TextInput* text_input;
    NumberInput* number_input;
    ByteInput* byte_input;
    VariableItemList* var_list;

    Nfc* nfc;
    NfcPoller* poller;

    /* current data */
    bool have_data;
    bool have_image; /* mem holds a tag image with valid OPT layout */
    bool have_uid;
    uint8_t uid[8];
    uint16_t block_count;
    uint8_t block_size;
    uint8_t mem[OPT_MAX_MEM];
    size_t mem_len;
    OptLayout layout;
    OptSection main;
    OptSection aux;

    /* raw read result from NFC thread */
    uint8_t rx_mem[OPT_MAX_MEM];
    size_t rx_len;
    uint8_t rx_uid[8];
    uint16_t rx_block_count;
    uint8_t rx_block_size;

    /* write job */
    uint8_t wbuf[OPT_MAX_MEM];
    bool write_ok;
    unsigned written_blocks;

    /* PC remote mode (RPC data exchange) */
    RpcAppSystem* rpc;
    bool remote_raw; /* write job uses remote_img instead of sections */
    bool remote_check_uid;
    uint8_t remote_uid[8];
    uint8_t remote_img[OPT_MAX_MEM];
    size_t remote_len;
    uint8_t rpc_rx[OPT_MAX_MEM + 16];
    size_t rpc_rx_len;
    uint8_t rpc_tx[OPT_MAX_MEM + 16];
    char remote_status[64];
    bool remote_menu; /* the menu (not the popup) is on screen */
    bool remote_result; /* the popup shows an outcome, the menu follows */
    FuriTimer* remote_timer; /* waits for the PC, or for a shown outcome */

    /* editor state */
    OptSecId cur_sec;
    uint32_t cur_key;
    const OptFieldDef* cur_def;
    OptTextMode text_mode;
    char text_buf[72];
    uint8_t byte_buf[16];
    int32_t number_result;
    uint8_t tag_sel[32]; /* bitmap for enum arrays (256 values) */

    /* result screen */
    char result_title[32];
    char result_msg[160];
    bool result_to_start;

    FuriString* str;
} OptApp;

extern const SceneManagerHandlers opt_scene_handlers;

/* helpers implemented in opt_app.c */
OptSection* opt_app_section(OptApp* app, OptSecId sec);
void opt_app_show_result(OptApp* app, const char* title, const char* msg, bool to_start);
bool opt_app_load_image(OptApp* app, const uint8_t* mem, size_t len, char* err, size_t err_len);
size_t opt_app_build_image(OptApp* app, uint8_t* out, char* err, size_t err_len);
bool opt_app_save_file(OptApp* app, const char* name);
bool opt_app_load_file(OptApp* app);
void opt_app_new_data(OptApp* app);
/* Asks before the app closes; one press of Back must not do it. */
bool opt_app_confirm_exit(OptApp* app);

/* PC remote mode (opt_remote.c) */
bool opt_remote_attach(OptApp* app, const char* args);
void opt_remote_detach(OptApp* app);
void opt_scene_remote_on_enter(void* ctx);
bool opt_scene_remote_on_event(void* ctx, SceneManagerEvent ev);
void opt_scene_remote_on_exit(void* ctx);

/* NFC (opt_nfc.c) */
void opt_nfc_start_read(OptApp* app);
void opt_nfc_start_write(OptApp* app);
void opt_nfc_stop(OptApp* app);
