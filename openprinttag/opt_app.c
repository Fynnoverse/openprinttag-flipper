#include "opt_app.h"
#include "opt_i18n.h"
#include <storage/storage.h>
#include <flipper_format/flipper_format.h>

#define TAG "OpenPrintTag"

OptSection* opt_app_section(OptApp* app, OptSecId sec) {
    return sec == OptSecMain ? &app->main : &app->aux;
}

void opt_app_show_result(OptApp* app, const char* title, const char* msg, bool to_start) {
    strlcpy(app->result_title, title, sizeof(app->result_title));
    if(msg != app->result_msg) strlcpy(app->result_msg, msg, sizeof(app->result_msg));
    app->result_to_start = to_start;
    scene_manager_next_scene(app->sm, OptSceneResult);
}

static const char* layout_err(OptLayoutResult r) {
    switch(r) {
    case OptLayoutNoCC: return opt_tr(S_ErrNoCC);
    case OptLayoutNoNdef: return opt_tr(S_ErrNoNdef);
    case OptLayoutNoRecord: return opt_tr(S_ErrNoRecord);
    case OptLayoutBadMeta: return opt_tr(S_ErrBadMeta);
    default: return opt_tr(S_ErrUnknown);
    }
}

bool opt_app_load_image(OptApp* app, const uint8_t* mem, size_t len, char* err, size_t err_len) {
    OptLayout lay;
    OptLayoutResult r = opt_layout_parse(mem, len, &lay);
    if(r != OptLayoutOk) {
        strlcpy(err, layout_err(r), err_len);
        return false;
    }
    if(!opt_cbor_decode_map(mem + lay.main_off, lay.main_size, &app->main)) {
        opt_section_clear(&app->main);
        strlcpy(err, opt_tr(S_ErrMainCbor), err_len);
        return false;
    }
    opt_section_clear(&app->aux);
    if(lay.has_aux && !opt_cbor_decode_map(mem + lay.aux_off, lay.aux_size, &app->aux)) {
        /* aux may be uninitialized; keep going with empty aux */
        opt_section_clear(&app->aux);
    }
    memmove(app->mem, mem, len);
    app->mem_len = len;
    app->layout = lay;
    app->have_image = true;
    app->have_data = true;
    return true;
}

void opt_app_new_data(OptApp* app) {
    opt_section_clear(&app->main);
    opt_section_clear(&app->aux);
    opt_field_set_int(&app->main, 8, 0); /* material_class = FFF */
    app->have_data = true;
    app->have_image = false;
    app->have_uid = false;
}

size_t opt_app_build_image(OptApp* app, uint8_t* out, char* err, size_t err_len) {
    size_t len;
    OptLayout lay;
    if(app->have_image) {
        memcpy(out, app->mem, app->mem_len);
        len = app->mem_len;
        lay = app->layout;
    } else {
        /* default: ICODE SLIX2 geometry */
        len = opt_layout_init(out, opt_usable_size(80, 4), 4, &lay);
        if(!len) {
            strlcpy(err, opt_tr(S_ErrLayoutInit), err_len);
            return 0;
        }
    }
    if(!opt_write_section(out, lay.main_off, lay.main_size, &app->main)) {
        strlcpy(err, opt_tr(S_ErrMainTooBig), err_len);
        return 0;
    }
    if(lay.has_aux && !opt_write_section(out, lay.aux_off, lay.aux_size, &app->aux)) {
        strlcpy(err, opt_tr(S_ErrAuxTooBig), err_len);
        return 0;
    }
    return len;
}

bool opt_app_save_file(OptApp* app, const char* name) {
    char err[48];
    size_t len = opt_app_build_image(app, app->wbuf, err, sizeof(err));
    if(!len) {
        opt_app_show_result(app, opt_tr(S_SaveFailed), err, false);
        return false;
    }
    Storage* storage = furi_record_open(RECORD_STORAGE);
    storage_simply_mkdir(storage, OPT_APP_FOLDER);
    FuriString* path = furi_string_alloc_printf("%s/%s%s", OPT_APP_FOLDER, name, OPT_FILE_EXT);
    File* file = storage_file_alloc(storage);
    bool ok = storage_file_open(file, furi_string_get_cstr(path), FSAM_WRITE, FSOM_CREATE_ALWAYS) &&
              storage_file_write(file, app->wbuf, len) == len;
    storage_file_close(file);
    storage_file_free(file);
    furi_record_close(RECORD_STORAGE);
    snprintf(app->result_msg, sizeof(app->result_msg), "%s%s", name, OPT_FILE_EXT);
    furi_string_free(path);
    opt_app_show_result(app, opt_tr(ok ? S_Saved : S_SaveFailed), app->result_msg, true);
    return ok;
}

/* Flipper .nfc dump of an ISO15693 / SLIX tag */
static bool load_nfc_file(OptApp* app, Storage* storage, const char* path, size_t* len) {
    FlipperFormat* ff = flipper_format_file_alloc(storage);
    bool ok = false;
    do {
        if(!flipper_format_file_open_existing(ff, path)) break;
        uint8_t uid[8];
        flipper_format_rewind(ff);
        app->have_uid = flipper_format_read_hex(ff, "UID", uid, 8);
        if(app->have_uid) memcpy(app->uid, uid, 8);
        uint32_t bc = 0;
        uint8_t bs = 0;
        flipper_format_rewind(ff);
        if(!flipper_format_read_uint32(ff, "Block Count", &bc, 1)) break;
        flipper_format_rewind(ff);
        if(!flipper_format_read_hex(ff, "Block Size", &bs, 1)) break;
        size_t total = (size_t)bc * bs;
        if(!total || total > OPT_MAX_MEM) break;
        flipper_format_rewind(ff);
        if(!flipper_format_read_hex(ff, "Data Content", app->rx_mem, (uint16_t)total)) break;
        app->block_count = (uint16_t)bc;
        app->block_size = bs;
        *len = total;
        ok = true;
    } while(false);
    flipper_format_free(ff);
    return ok;
}

bool opt_app_load_file(OptApp* app) {
    FuriString* path = furi_string_alloc_set(OPT_APP_FOLDER);
    DialogsFileBrowserOptions opts;
    dialog_file_browser_set_basic_options(&opts, "*", NULL);
    opts.base_path = OPT_APP_FOLDER;
    opts.hide_ext = false;
    opts.hide_dot_files = true; /* keeps .settings.txt out of the list */
    Storage* storage = furi_record_open(RECORD_STORAGE);
    storage_simply_mkdir(storage, OPT_APP_FOLDER);
    bool picked = dialog_file_browser_show(app->dialogs, path, path, &opts);
    bool ok = false;
    if(picked) {
        const char* p = furi_string_get_cstr(path);
        size_t len = 0;
        bool read = false;
        if(furi_string_end_with_str(path, ".nfc")) {
            read = load_nfc_file(app, storage, p, &len);
        } else {
            File* file = storage_file_alloc(storage);
            if(storage_file_open(file, p, FSAM_READ, FSOM_OPEN_EXISTING)) {
                len = storage_file_read(file, app->rx_mem, OPT_MAX_MEM);
                read = len > 0;
            }
            storage_file_close(file);
            storage_file_free(file);
            app->have_uid = false;
        }
        char err[64];
        if(!read) {
            opt_app_show_result(app, opt_tr(S_LoadFailed), opt_tr(S_ReadFileFailed), false);
        } else if(!opt_app_load_image(app, app->rx_mem, len, err, sizeof(err))) {
            opt_app_show_result(app, opt_tr(S_NoOpt), err, false);
        } else {
            ok = true;
        }
    }
    furi_record_close(RECORD_STORAGE);
    furi_string_free(path);
    return ok;
}

/* ======================= app lifecycle ======================= */

static bool custom_cb(void* ctx, uint32_t event) {
    OptApp* app = ctx;
    return scene_manager_handle_custom_event(app->sm, event);
}

bool opt_app_confirm_exit(OptApp* app) {
    DialogMessage* m = dialog_message_alloc();
    dialog_message_set_header(m, opt_tr(S_ExitHeader), 64, 0, AlignCenter, AlignTop);
    dialog_message_set_text(m, opt_tr(S_ExitText), 64, 32, AlignCenter, AlignCenter);
    dialog_message_set_buttons(m, opt_tr(S_PcNo), NULL, opt_tr(S_PcYes));
    DialogMessageButton r = dialog_message_show(app->dialogs, m);
    dialog_message_free(m);
    return r == DialogMessageButtonRight;
}

static bool back_cb(void* ctx) {
    OptApp* app = ctx;
    return scene_manager_handle_back_event(app->sm);
}

static OptApp* opt_app_alloc(void) {
    OptApp* app = malloc(sizeof(OptApp));
    memset(app, 0, sizeof(OptApp));
    opt_settings_load();
    app->str = furi_string_alloc();
    app->gui = furi_record_open(RECORD_GUI);
    app->notifications = furi_record_open(RECORD_NOTIFICATION);
    app->dialogs = furi_record_open(RECORD_DIALOGS);
    app->nfc = nfc_alloc();

    app->vd = view_dispatcher_alloc();
    app->sm = scene_manager_alloc(&opt_scene_handlers, app);
    view_dispatcher_set_event_callback_context(app->vd, app);
    view_dispatcher_set_custom_event_callback(app->vd, custom_cb);
    view_dispatcher_set_navigation_event_callback(app->vd, back_cb);
    view_dispatcher_attach_to_gui(app->vd, app->gui, ViewDispatcherTypeFullscreen);

    app->submenu = submenu_alloc();
    view_dispatcher_add_view(app->vd, OptViewSubmenu, submenu_get_view(app->submenu));
    app->popup = popup_alloc();
    view_dispatcher_add_view(app->vd, OptViewPopup, popup_get_view(app->popup));
    app->text_box = text_box_alloc();
    view_dispatcher_add_view(app->vd, OptViewTextBox, text_box_get_view(app->text_box));
    app->text_input = text_input_alloc();
    view_dispatcher_add_view(app->vd, OptViewTextInput, text_input_get_view(app->text_input));
    app->number_input = number_input_alloc();
    view_dispatcher_add_view(app->vd, OptViewNumberInput, number_input_get_view(app->number_input));
    app->byte_input = byte_input_alloc();
    view_dispatcher_add_view(app->vd, OptViewByteInput, byte_input_get_view(app->byte_input));
    app->var_list = variable_item_list_alloc();
    view_dispatcher_add_view(app->vd, OptViewVarList, variable_item_list_get_view(app->var_list));
    return app;
}

static void opt_app_free(OptApp* app) {
    opt_nfc_stop(app);
    opt_remote_detach(app);
    view_dispatcher_remove_view(app->vd, OptViewSubmenu);
    view_dispatcher_remove_view(app->vd, OptViewPopup);
    view_dispatcher_remove_view(app->vd, OptViewTextBox);
    view_dispatcher_remove_view(app->vd, OptViewTextInput);
    view_dispatcher_remove_view(app->vd, OptViewNumberInput);
    view_dispatcher_remove_view(app->vd, OptViewByteInput);
    view_dispatcher_remove_view(app->vd, OptViewVarList);
    submenu_free(app->submenu);
    popup_free(app->popup);
    text_box_free(app->text_box);
    text_input_free(app->text_input);
    number_input_free(app->number_input);
    byte_input_free(app->byte_input);
    variable_item_list_free(app->var_list);
    scene_manager_free(app->sm);
    view_dispatcher_free(app->vd);
    nfc_free(app->nfc);
    opt_section_clear(&app->main);
    opt_section_clear(&app->aux);
    furi_string_free(app->str);
    furi_record_close(RECORD_DIALOGS);
    furi_record_close(RECORD_NOTIFICATION);
    furi_record_close(RECORD_GUI);
    free(app);
}

int32_t openprinttag_app(void* p) {
    OptApp* app = opt_app_alloc();
    if(opt_remote_attach(app, (const char*)p))
        scene_manager_next_scene(app->sm, OptSceneRemote);
    else
        scene_manager_next_scene(app->sm, OptSceneStart);
    view_dispatcher_run(app->vd);
    opt_app_free(app);
    return 0;
}
