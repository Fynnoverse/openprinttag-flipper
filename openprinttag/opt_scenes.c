#include "opt_app.h"
#include "opt_i18n.h"
#include <datetime/datetime.h>
#include <furi_hal_rtc.h>

static void submenu_cb(void* ctx, uint32_t index) {
    OptApp* app = ctx;
    view_dispatcher_send_custom_event(app->vd, index);
}

/* =========================== Start =========================== */

enum {
    StartRead,
    StartView,
    StartEditMain,
    StartEditAux,
    StartWrite,
    StartNew,
    StartSave,
    StartLoad,
    StartLanguage,
};

static void scene_start_enter(void* ctx) {
    OptApp* app = ctx;
    Submenu* m = app->submenu;
    submenu_reset(m);
    submenu_set_header(m, "OpenPrintTag");
    submenu_add_item(m, opt_tr(S_MenuRead), StartRead, submenu_cb, app);
    submenu_add_item(m, opt_tr(S_MenuView), StartView, submenu_cb, app);
    submenu_add_item(m, opt_tr(S_MenuEditMain), StartEditMain, submenu_cb, app);
    submenu_add_item(m, opt_tr(S_MenuEditAux), StartEditAux, submenu_cb, app);
    submenu_add_item(m, opt_tr(S_MenuWrite), StartWrite, submenu_cb, app);
    submenu_add_item(m, opt_tr(S_MenuNew), StartNew, submenu_cb, app);
    submenu_add_item(m, opt_tr(S_MenuSave), StartSave, submenu_cb, app);
    submenu_add_item(m, opt_tr(S_MenuLoad), StartLoad, submenu_cb, app);
    submenu_add_item(m, opt_tr(S_MenuLanguage), StartLanguage, submenu_cb, app);
    submenu_set_selected_item(m, scene_manager_get_scene_state(app->sm, OptSceneStart));
    view_dispatcher_switch_to_view(app->vd, OptViewSubmenu);
}

static bool scene_start_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    /* Back here would close the app: unhandled only when confirmed */
    if(ev.type == SceneManagerEventTypeBack) return !opt_app_confirm_exit(app);
    if(ev.type != SceneManagerEventTypeCustom) return false;
    uint32_t e = ev.event;
    scene_manager_set_scene_state(app->sm, OptSceneStart, e);
    bool needs_data = (e == StartView || e == StartEditMain || e == StartEditAux ||
                       e == StartWrite || e == StartSave);
    if(needs_data && !app->have_data) {
        opt_app_show_result(app, opt_tr(S_NoDataTitle), opt_tr(S_NoDataMsg), false);
        return true;
    }
    switch(e) {
    case StartRead: scene_manager_next_scene(app->sm, OptSceneRead); break;
    case StartView: scene_manager_next_scene(app->sm, OptSceneView); break;
    case StartEditMain:
        app->cur_sec = OptSecMain;
        scene_manager_set_scene_state(app->sm, OptSceneFields, 0);
        scene_manager_next_scene(app->sm, OptSceneFields);
        break;
    case StartEditAux:
        app->cur_sec = OptSecAux;
        scene_manager_set_scene_state(app->sm, OptSceneFields, 0);
        scene_manager_next_scene(app->sm, OptSceneFields);
        break;
    case StartWrite: scene_manager_next_scene(app->sm, OptSceneWrite); break;
    case StartNew:
        opt_app_new_data(app);
        app->cur_sec = OptSecMain;
        scene_manager_set_scene_state(app->sm, OptSceneFields, 0);
        scene_manager_next_scene(app->sm, OptSceneFields);
        break;
    case StartSave:
        app->text_mode = OptTextModeFilename;
        app->cur_def = NULL;
        strlcpy(app->text_buf, "spool", sizeof(app->text_buf));
        scene_manager_next_scene(app->sm, OptSceneEditText);
        break;
    case StartLoad:
        if(opt_app_load_file(app)) scene_manager_next_scene(app->sm, OptSceneView);
        break;
    case StartLanguage:
        opt_lang_set(opt_lang_get() == OptLangEn ? OptLangDe : OptLangEn);
        opt_settings_save();
        scene_start_enter(app); /* rebuild menu in the new language */
        break;
    }
    return true;
}

static void scene_start_exit(void* ctx) {
    OptApp* app = ctx;
    submenu_reset(app->submenu);
}

/* =========================== Read / Write =========================== */

static void nfc_popup(OptApp* app, const char* header) {
    Popup* p = app->popup;
    popup_reset(p);
    popup_set_header(p, header, 64, 4, AlignCenter, AlignTop);
    popup_set_text(p, opt_tr(S_HoldTag), 64, 22, AlignCenter, AlignTop);
    view_dispatcher_switch_to_view(app->vd, OptViewPopup);
    notification_message(app->notifications, &sequence_blink_start_cyan);
}

static void scene_read_enter(void* ctx) {
    OptApp* app = ctx;
    nfc_popup(app, opt_tr(S_Reading));
    opt_nfc_start_read(app);
}

static bool scene_read_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type != SceneManagerEventTypeCustom || ev.event != OptEvTagRead) return false;
    opt_nfc_stop(app);
    notification_message(app->notifications, &sequence_blink_stop);
    char err[64];
    if(opt_app_load_image(app, app->rx_mem, app->rx_len, err, sizeof(err))) {
        memcpy(app->uid, app->rx_uid, 8);
        app->have_uid = true;
        app->block_count = app->rx_block_count;
        app->block_size = app->rx_block_size;
        notification_message(app->notifications, &sequence_success);
        scene_manager_next_scene(app->sm, OptSceneView);
    } else {
        notification_message(app->notifications, &sequence_error);
        snprintf(app->result_msg, sizeof(app->result_msg), opt_tr(S_ReadNoOptFmt), err);
        opt_app_show_result(app, opt_tr(S_NoOpt), app->result_msg, true);
    }
    return true;
}

static void scene_nfc_exit(void* ctx) {
    OptApp* app = ctx;
    opt_nfc_stop(app);
    notification_message(app->notifications, &sequence_blink_stop);
    popup_reset(app->popup);
}

static void scene_write_enter(void* ctx) {
    OptApp* app = ctx;
    nfc_popup(app, opt_tr(S_Writing));
    opt_nfc_start_write(app);
}

static bool scene_write_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type != SceneManagerEventTypeCustom || ev.event != OptEvTagWritten) return false;
    opt_nfc_stop(app);
    notification_message(app->notifications, &sequence_blink_stop);
    notification_message(
        app->notifications, app->write_ok ? &sequence_success : &sequence_error);
    opt_app_show_result(app, opt_tr(app->write_ok ? S_WriteOk : S_WriteFailed), app->result_msg, true);
    return true;
}

/* =========================== View =========================== */

static void append_section(OptApp* app, OptSecId sec, const char* title) {
    OptSection* s = opt_app_section(app, sec);
    FuriString* str = app->str;
    char val[96];
    furi_string_cat_printf(str, "--- %s ---\n", title);
    if(!s->count) furi_string_cat_str(str, opt_tr(S_Empty));
    size_t n;
    const OptFieldDef* defs = opt_defs(sec, &n);
    /* known fields in dictionary order */
    for(size_t i = 0; i < n; i++) {
        const OptField* f = opt_section_cget(s, defs[i].key);
        if(!f) continue;
        opt_format_value(&defs[i], f, val, sizeof(val), true);
        furi_string_cat_printf(str, "%s: %s\n", opt_def_name(&defs[i]), val);
    }
    for(uint8_t i = 0; i < s->count; i++) {
        const OptField* f = &s->fields[i];
        if(opt_find_def(sec, f->key)) continue;
        opt_format_value(NULL, f, val, sizeof(val), true);
        if(f->key & 0x80000000u)
            furi_string_cat_printf(str, "?: %s\n", val);
        else
            furi_string_cat_printf(str, "#%lu: %s\n", (unsigned long)f->key, val);
    }
}

static void scene_view_enter(void* ctx) {
    OptApp* app = ctx;
    FuriString* str = app->str;
    furi_string_reset(str);
    char num[24], num2[24];

    /* remaining filament */
    const OptField* full = opt_section_cget(&app->main, 17);
    if(!full) full = opt_section_cget(&app->main, 16);
    const OptField* used = opt_section_cget(&app->aux, 0);
    if(full) {
        double rem = opt_field_as_double(full) - (used ? opt_field_as_double(used) : 0);
        opt_fmt_number(num, sizeof(num), rem);
        opt_fmt_number(num2, sizeof(num2), opt_field_as_double(full));
        furi_string_cat_printf(str, opt_tr(S_RemainingFmt), num, num2);
    }
    if(app->have_uid) {
        furi_string_cat_str(str, "UID: ");
        for(int i = 0; i < 8; i++)
            furi_string_cat_printf(str, "%02X", app->uid[i]);
        furi_string_cat_str(str, "\n");
    }
    if(app->have_image) {
        uint8_t tmp[OPT_SECTION_MAX];
        size_t mu = opt_cbor_encode_map(&app->main, tmp, sizeof(tmp));
        furi_string_cat_printf(
            str, "Main: %u/%u B", (unsigned)mu, (unsigned)app->layout.main_size);
        if(app->layout.has_aux) {
            size_t au = opt_cbor_encode_map(&app->aux, tmp, sizeof(tmp));
            furi_string_cat_printf(
                str, "  Aux: %u/%u B", (unsigned)au, (unsigned)app->layout.aux_size);
        }
        furi_string_cat_str(str, "\n");
    }
    append_section(app, OptSecMain, opt_tr(S_SecMaterial));
    append_section(app, OptSecAux, opt_tr(S_SecUsage));

    text_box_reset(app->text_box);
    text_box_set_font(app->text_box, TextBoxFontText);
    text_box_set_focus(app->text_box, TextBoxFocusStart);
    text_box_set_text(app->text_box, furi_string_get_cstr(str));
    view_dispatcher_switch_to_view(app->vd, OptViewTextBox);
}

static bool scene_view_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type == SceneManagerEventTypeBack) {
        /* after read/load go straight back to the menu */
        return scene_manager_search_and_switch_to_previous_scene(app->sm, OptSceneStart);
    }
    return false;
}

static void scene_view_exit(void* ctx) {
    OptApp* app = ctx;
    text_box_reset(app->text_box);
}

/* =========================== Field list =========================== */

#define FIELD_IDX_UNKNOWN 500
#define FIELD_IDX_INFO    999

static void scene_fields_enter(void* ctx) {
    OptApp* app = ctx;
    Submenu* m = app->submenu;
    OptSection* s = opt_app_section(app, app->cur_sec);
    submenu_reset(m);
    submenu_set_header(m, opt_tr(app->cur_sec == OptSecMain ? S_HdrMain : S_HdrAux));
    size_t n;
    const OptFieldDef* defs = opt_defs(app->cur_sec, &n);
    char val[48];
    for(size_t i = 0; i < n; i++) {
        const OptField* f = opt_section_cget(s, defs[i].key);
        opt_format_value(&defs[i], f, val, sizeof(val), false);
        furi_string_printf(app->str, "%s: %s", opt_def_name(&defs[i]), val);
        submenu_add_item(m, furi_string_get_cstr(app->str), i, submenu_cb, app);
    }
    for(uint8_t i = 0; i < s->count; i++) {
        const OptField* f = &s->fields[i];
        if(opt_find_def(app->cur_sec, f->key)) continue;
        opt_format_value(NULL, f, val, sizeof(val), false);
        if(f->key & 0x80000000u)
            furi_string_printf(app->str, "?: %s", val);
        else
            furi_string_printf(app->str, "#%lu: %s", (unsigned long)f->key, val);
        submenu_add_item(m, furi_string_get_cstr(app->str), FIELD_IDX_UNKNOWN + i, submenu_cb, app);
    }
    uint8_t tmp[OPT_SECTION_MAX];
    size_t used = opt_cbor_encode_map(s, tmp, sizeof(tmp));
    if(app->have_image) {
        size_t cap = app->cur_sec == OptSecMain ? app->layout.main_size : app->layout.aux_size;
        furi_string_printf(app->str, opt_tr(S_SizeCapFmt), (unsigned)used, (unsigned)cap);
    } else {
        furi_string_printf(app->str, opt_tr(S_SizeFmt), (unsigned)used);
    }
    submenu_add_item(m, furi_string_get_cstr(app->str), FIELD_IDX_INFO, submenu_cb, app);
    submenu_set_selected_item(m, scene_manager_get_scene_state(app->sm, OptSceneFields));
    view_dispatcher_switch_to_view(app->vd, OptViewSubmenu);
}

static void open_editor(OptApp* app) {
    const OptFieldDef* d = app->cur_def;
    if(!d) return;
    app->text_mode = OptTextModeField;
    switch(d->type) {
    case FtInt:
    case FtTime: scene_manager_next_scene(app->sm, OptSceneEditNumber); break;
    case FtBigInt:
    case FtNum:
    case FtText:
    case FtLab: scene_manager_next_scene(app->sm, OptSceneEditText); break;
    case FtUuid:
    case FtColor: scene_manager_next_scene(app->sm, OptSceneEditBytes); break;
    case FtEnum: scene_manager_next_scene(app->sm, OptSceneEditEnum); break;
    case FtEnumArray: scene_manager_next_scene(app->sm, OptSceneEditTags); break;
    }
}

static bool scene_fields_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type != SceneManagerEventTypeCustom) return false;
    uint32_t e = ev.event;
    if(e == FIELD_IDX_INFO) return true;
    scene_manager_set_scene_state(app->sm, OptSceneFields, e);
    OptSection* s = opt_app_section(app, app->cur_sec);
    if(e >= FIELD_IDX_UNKNOWN) {
        uint32_t idx = e - FIELD_IDX_UNKNOWN;
        if(idx >= s->count) return true;
        app->cur_key = s->fields[idx].key;
        app->cur_def = NULL;
        scene_manager_next_scene(app->sm, OptSceneFieldAction);
        return true;
    }
    size_t n;
    const OptFieldDef* defs = opt_defs(app->cur_sec, &n);
    if(e >= n) return true;
    app->cur_def = &defs[e];
    app->cur_key = defs[e].key;
    if(opt_section_get(s, app->cur_key))
        scene_manager_next_scene(app->sm, OptSceneFieldAction);
    else
        open_editor(app);
    return true;
}

/* =========================== Field action =========================== */

enum {
    ActionEdit,
    ActionDelete,
};

static void scene_action_enter(void* ctx) {
    OptApp* app = ctx;
    Submenu* m = app->submenu;
    submenu_reset(m);
    if(app->cur_def)
        submenu_set_header(m, opt_def_name(app->cur_def));
    else {
        furi_string_printf(app->str, opt_tr(S_UnknownKeyFmt), (unsigned long)app->cur_key);
        submenu_set_header(m, furi_string_get_cstr(app->str));
    }
    if(app->cur_def) submenu_add_item(m, opt_tr(S_Edit), ActionEdit, submenu_cb, app);
    submenu_add_item(m, opt_tr(S_DeleteField), ActionDelete, submenu_cb, app);
    view_dispatcher_switch_to_view(app->vd, OptViewSubmenu);
}

static bool scene_action_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type != SceneManagerEventTypeCustom) return false;
    if(ev.event == ActionDelete) {
        opt_section_remove(opt_app_section(app, app->cur_sec), app->cur_key);
        scene_manager_previous_scene(app->sm);
    } else if(ev.event == ActionEdit) {
        /* editor returns to the field list, not to this menu */
        scene_manager_previous_scene(app->sm);
        open_editor(app);
    }
    return true;
}

/* =========================== Number input =========================== */

static void number_cb(void* ctx, int32_t number) {
    OptApp* app = ctx;
    app->number_result = number;
    view_dispatcher_send_custom_event(app->vd, OptEvNumberDone);
}

static void scene_number_enter(void* ctx) {
    OptApp* app = ctx;
    const OptFieldDef* d = app->cur_def;
    const OptField* f = opt_section_cget(opt_app_section(app, app->cur_sec), app->cur_key);
    int32_t cur, min, max;
    if(d->type == FtTime) {
        DateTime dt;
        if(f && f->type == OptValInt && f->i >= 0 && f->i <= 0xFFFFFFFFll)
            datetime_timestamp_to_datetime((uint32_t)f->i, &dt);
        else
            furi_hal_rtc_get_datetime(&dt);
        cur = dt.year * 10000 + dt.month * 100 + dt.day;
        min = 20000101;
        max = 20991231;
        furi_string_printf(app->str, opt_tr(S_DateFmt), opt_def_name(d));
    } else {
        cur = (f && f->type == OptValInt) ? (int32_t)f->i : 0;
        if(f && f->type == OptValFloat) cur = (int32_t)f->f;
        min = -99999;
        max = 99999999;
        if(d->unit)
            furi_string_printf(app->str, "%s (%s)", opt_def_name(d), d->unit);
        else
            furi_string_set_str(app->str, opt_def_name(d));
    }
    number_input_set_header_text(app->number_input, furi_string_get_cstr(app->str));
    number_input_set_result_callback(app->number_input, number_cb, app, cur, min, max);
    view_dispatcher_switch_to_view(app->vd, OptViewNumberInput);
}

static bool scene_number_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type != SceneManagerEventTypeCustom || ev.event != OptEvNumberDone) return false;
    OptSection* s = opt_app_section(app, app->cur_sec);
    int32_t v = app->number_result;
    if(app->cur_def->type == FtTime) {
        DateTime dt = {0};
        dt.year = v / 10000;
        dt.month = (v / 100) % 100;
        dt.day = v % 100;
        if(dt.month < 1 || dt.month > 12 || dt.day < 1 || dt.day > 31 || dt.year < 2000) {
            opt_app_show_result(app, opt_tr(S_InvalidDate), opt_tr(S_InvalidDateMsg), false);
            return true;
        }
        opt_field_set_int(s, app->cur_key, datetime_datetime_to_timestamp(&dt));
    } else {
        opt_field_set_int(s, app->cur_key, v);
    }
    scene_manager_previous_scene(app->sm);
    return true;
}

/* =========================== Text input =========================== */

static void text_cb(void* ctx) {
    OptApp* app = ctx;
    view_dispatcher_send_custom_event(app->vd, OptEvTextDone);
}

static void scene_text_enter(void* ctx) {
    OptApp* app = ctx;
    TextInput* ti = app->text_input;
    text_input_reset(ti);
    size_t buf_size = sizeof(app->text_buf);
    if(app->text_mode == OptTextModeFilename) {
        text_input_set_header_text(ti, opt_tr(S_FileName));
        buf_size = 32;
        text_input_set_minimum_length(ti, 1);
    } else {
        const OptFieldDef* d = app->cur_def;
        const OptField* f = opt_section_cget(opt_app_section(app, app->cur_sec), app->cur_key);
        app->text_buf[0] = 0;
        if(f) {
            if(d->type == FtText && f->type == OptValText)
                strlcpy(app->text_buf, (const char*)f->buf, sizeof(app->text_buf));
            else if(d->type == FtBigInt && f->type == OptValInt)
                opt_fmt_int(app->text_buf, sizeof(app->text_buf), f->i);
            else if(d->type == FtNum)
                opt_fmt_number(app->text_buf, sizeof(app->text_buf), opt_field_as_double(f));
            else if(d->type == FtLab && f->type == OptValArray) {
                size_t o = 0;
                for(uint8_t i = 0; i < f->count && o + 12 < sizeof(app->text_buf); i++) {
                    if(i) app->text_buf[o++] = ' ';
                    opt_fmt_number(app->text_buf + o, sizeof(app->text_buf) - o, f->items[i]);
                    o = strlen(app->text_buf);
                }
            }
        }
        if(d->type == FtText) {
            buf_size = d->max + 1;
            if(buf_size > sizeof(app->text_buf)) buf_size = sizeof(app->text_buf);
            furi_string_printf(app->str, "%s (max %u)", opt_def_name(d), d->max);
        } else if(d->type == FtLab) {
            furi_string_printf(app->str, "%s: L a b", opt_def_name(d));
        } else if(d->unit) {
            furi_string_printf(app->str, "%s (%s)", opt_def_name(d), d->unit);
        } else {
            furi_string_set_str(app->str, opt_def_name(d));
        }
        text_input_set_header_text(ti, furi_string_get_cstr(app->str));
        text_input_set_minimum_length(ti, 0);
    }
    app->text_buf[buf_size - 1] = 0;
    text_input_set_result_callback(ti, text_cb, app, app->text_buf, buf_size, false);
    view_dispatcher_switch_to_view(app->vd, OptViewTextInput);
}

static bool parse_number(const char* in, double* out) {
    char tmp[40];
    strlcpy(tmp, in, sizeof(tmp));
    for(char* c = tmp; *c; c++)
        if(*c == ',') *c = '.';
    char* end;
    *out = strtod(tmp, &end);
    return end != tmp && *end == 0 && opt_is_finite(*out);
}

static bool scene_text_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type != SceneManagerEventTypeCustom || ev.event != OptEvTextDone) return false;
    if(app->text_mode == OptTextModeFilename) {
        scene_manager_previous_scene(app->sm);
        opt_app_save_file(app, app->text_buf);
        return true;
    }
    OptSection* s = opt_app_section(app, app->cur_sec);
    const OptFieldDef* d = app->cur_def;
    const char* t = app->text_buf;
    if(t[0] == 0) {
        opt_section_remove(s, app->cur_key);
        scene_manager_previous_scene(app->sm);
        return true;
    }
    switch(d->type) {
    case FtText: opt_field_set_text(s, app->cur_key, t); break;
    case FtBigInt: {
        char* end;
        unsigned long long v = strtoull(t, &end, 10);
        if(*end || end == t) {
            opt_app_show_result(app, opt_tr(S_InvalidNumber), opt_tr(S_DigitsOnly), false);
            return true;
        }
        opt_field_set_int(s, app->cur_key, (int64_t)v);
        break;
    }
    case FtNum: {
        double v;
        if(!parse_number(t, &v)) {
            opt_app_show_result(app, opt_tr(S_InvalidNumber), opt_tr(S_NumberExample), false);
            return true;
        }
        opt_field_set_number(s, app->cur_key, v);
        break;
    }
    case FtLab: {
        double vals[3];
        int count = 0;
        char tmp[72];
        strlcpy(tmp, t, sizeof(tmp));
        char* p = tmp;
        while(*p && count < 3) {
            while(*p == ' ' || *p == '_' || *p == ';' || *p == '/')
                p++;
            if(!*p) break;
            char* start = p;
            while(*p && *p != ' ' && *p != '_' && *p != ';' && *p != '/')
                p++;
            char save = *p;
            *p = 0;
            if(!parse_number(start, &vals[count])) break;
            count++;
            *p = save;
        }
        if(count != 3) {
            opt_app_show_result(app, opt_tr(S_InvalidLab), opt_tr(S_InvalidLabMsg), false);
            return true;
        }
        OptField* f = opt_section_put(s, app->cur_key);
        if(f) {
            f->type = OptValArray;
            f->count = 3;
            f->float_mask = 0;
            for(int i = 0; i < 3; i++) {
                f->items[i] = vals[i];
                if(!opt_is_whole(vals[i])) f->float_mask |= 1u << i;
            }
        }
        break;
    }
    default: break;
    }
    scene_manager_previous_scene(app->sm);
    return true;
}

static void scene_text_exit(void* ctx) {
    OptApp* app = ctx;
    text_input_reset(app->text_input);
}

/* =========================== Byte input =========================== */

static void bytes_cb(void* ctx) {
    OptApp* app = ctx;
    view_dispatcher_send_custom_event(app->vd, OptEvBytesDone);
}

static void scene_bytes_enter(void* ctx) {
    OptApp* app = ctx;
    const OptFieldDef* d = app->cur_def;
    const OptField* f = opt_section_cget(opt_app_section(app, app->cur_sec), app->cur_key);
    uint8_t count = d->type == FtColor ? 4 : 16;
    memset(app->byte_buf, 0, sizeof(app->byte_buf));
    if(d->type == FtColor) app->byte_buf[3] = 0xFF;
    if(f && f->type == OptValBytes) memcpy(app->byte_buf, f->buf, f->len < count ? f->len : count);
    furi_string_printf(app->str, d->type == FtColor ? "%s R G B A" : "%s", opt_def_name(d));
    byte_input_set_header_text(app->byte_input, furi_string_get_cstr(app->str));
    byte_input_set_result_callback(app->byte_input, bytes_cb, NULL, app, app->byte_buf, count);
    view_dispatcher_switch_to_view(app->vd, OptViewByteInput);
}

static bool scene_bytes_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type != SceneManagerEventTypeCustom || ev.event != OptEvBytesDone) return false;
    OptSection* s = opt_app_section(app, app->cur_sec);
    if(app->cur_def->type == FtColor) {
        opt_field_set_bytes(s, app->cur_key, app->byte_buf, app->byte_buf[3] == 0xFF ? 3 : 4);
    } else {
        opt_field_set_bytes(s, app->cur_key, app->byte_buf, 16);
    }
    scene_manager_previous_scene(app->sm);
    return true;
}

/* =========================== Enum =========================== */

static void scene_enum_enter(void* ctx) {
    OptApp* app = ctx;
    const OptFieldDef* d = app->cur_def;
    const OptField* f = opt_section_cget(opt_app_section(app, app->cur_sec), app->cur_key);
    int64_t cur = (f && f->type == OptValInt) ? f->i : -1;
    Submenu* m = app->submenu;
    submenu_reset(m);
    submenu_set_header(m, opt_def_name(d));
    for(uint16_t i = 0; i < d->en->count; i++) {
        if(!d->en->names[i]) continue;
        furi_string_printf(app->str, "%s%s", i == cur ? "> " : "", opt_enum_label(d->en, i));
        submenu_add_item(m, furi_string_get_cstr(app->str), i, submenu_cb, app);
    }
    if(cur >= 0 && cur < d->en->count) submenu_set_selected_item(m, (uint32_t)cur);
    view_dispatcher_switch_to_view(app->vd, OptViewSubmenu);
}

static bool scene_enum_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type != SceneManagerEventTypeCustom) return false;
    opt_field_set_int(opt_app_section(app, app->cur_sec), app->cur_key, ev.event);
    scene_manager_previous_scene(app->sm);
    return true;
}

/* =========================== Enum array (tags) =========================== */

static const char* on_off_text(uint8_t on) {
    return on ? opt_tr(S_On) : "-";
}

static void tags_change_cb(VariableItem* item) {
    OptApp* app = variable_item_get_context(item);
    uint8_t v = variable_item_get_current_value_index(item);
    variable_item_set_current_value_text(item, on_off_text(v));
    /* find which enum value this item is: scan labels is costly, so the list
       index is mapped through the enum table (NULL entries are skipped) */
    uint8_t list_idx = variable_item_list_get_selected_item_index(app->var_list);
    const OptEnum* en = app->cur_def->en;
    uint16_t k = 0;
    for(uint16_t i = 0; i < en->count; i++) {
        if(!en->names[i]) continue;
        if(k == list_idx) {
            if(v)
                app->tag_sel[i / 8] |= (1u << (i % 8));
            else
                app->tag_sel[i / 8] &= ~(1u << (i % 8));
            break;
        }
        k++;
    }
}

static void scene_tags_enter(void* ctx) {
    OptApp* app = ctx;
    const OptFieldDef* d = app->cur_def;
    const OptField* f = opt_section_cget(opt_app_section(app, app->cur_sec), app->cur_key);
    memset(app->tag_sel, 0, sizeof(app->tag_sel));
    if(f && f->type == OptValArray) {
        for(uint8_t i = 0; i < f->count; i++) {
            double v = f->items[i];
            if(!((f->float_mask >> i) & 1) && v >= 0 && v < 256) {
                uint16_t iv = (uint16_t)v;
                app->tag_sel[iv / 8] |= (1u << (iv % 8));
            }
        }
    }
    VariableItemList* vl = app->var_list;
    variable_item_list_reset(vl);
    for(uint16_t i = 0; i < d->en->count && i < 256; i++) {
        if(!d->en->names[i]) continue;
        VariableItem* it =
            variable_item_list_add(vl, opt_enum_label(d->en, i), 2, tags_change_cb, app);
        uint8_t on = (app->tag_sel[i / 8] >> (i % 8)) & 1;
        variable_item_set_current_value_index(it, on);
        variable_item_set_current_value_text(it, on_off_text(on));
    }
    view_dispatcher_switch_to_view(app->vd, OptViewVarList);
}

static bool scene_tags_event(void* ctx, SceneManagerEvent ev) {
    UNUSED(ctx);
    UNUSED(ev);
    return false;
}

static void scene_tags_exit(void* ctx) {
    OptApp* app = ctx;
    const OptFieldDef* d = app->cur_def;
    OptSection* s = opt_app_section(app, app->cur_sec);
    const OptField* old = opt_section_cget(s, app->cur_key);
    /* keep values not in our dictionary (unknown enum values must be preserved) */
    double keep[OPT_MAX_ARRAY];
    uint16_t keep_mask = 0;
    uint8_t keep_n = 0;
    bool existed = old != NULL;
    if(old && old->type == OptValArray) {
        for(uint8_t i = 0; i < old->count; i++) {
            double v = old->items[i];
            bool fl = (old->float_mask >> i) & 1;
            bool known = !fl && v >= 0 && v < d->en->count && d->en->names[(int)v];
            if(!known && keep_n < OPT_MAX_ARRAY) {
                if(fl) keep_mask |= 1u << keep_n;
                keep[keep_n++] = v;
            }
        }
    }
    uint8_t total = 0;
    for(uint16_t i = 0; i < d->en->count; i++)
        if(d->en->names[i] && ((app->tag_sel[i / 8] >> (i % 8)) & 1)) total++;
    if(!existed && total == 0 && keep_n == 0) {
        variable_item_list_reset(app->var_list);
        return;
    }
    OptField* f = opt_section_put(s, app->cur_key);
    if(f) {
        f->type = OptValArray;
        uint8_t n = 0;
        for(uint16_t i = 0; i < d->en->count && n < d->max && n < OPT_MAX_ARRAY; i++)
            if(d->en->names[i] && ((app->tag_sel[i / 8] >> (i % 8)) & 1)) f->items[n++] = i;
        for(uint8_t i = 0; i < keep_n && n < OPT_MAX_ARRAY; i++) {
            if((keep_mask >> i) & 1) f->float_mask |= 1u << n;
            f->items[n++] = keep[i];
        }
        f->count = n;
    }
    variable_item_list_reset(app->var_list);
}

/* =========================== Result =========================== */

static void scene_result_enter(void* ctx) {
    OptApp* app = ctx;
    Popup* p = app->popup;
    popup_reset(p);
    popup_set_header(p, app->result_title, 64, 2, AlignCenter, AlignTop);
    popup_set_text(p, app->result_msg, 64, 16, AlignCenter, AlignTop);
    view_dispatcher_switch_to_view(app->vd, OptViewPopup);
}

static bool scene_result_event(void* ctx, SceneManagerEvent ev) {
    OptApp* app = ctx;
    if(ev.type == SceneManagerEventTypeBack && app->result_to_start) {
        return scene_manager_search_and_switch_to_previous_scene(app->sm, OptSceneStart);
    }
    return false;
}

static void scene_result_exit(void* ctx) {
    OptApp* app = ctx;
    popup_reset(app->popup);
}

/* =========================== tables =========================== */

static void noop_exit(void* ctx) {
    UNUSED(ctx);
}

static void (*const opt_on_enter[])(void*) = {
    scene_start_enter,
    scene_read_enter,
    scene_write_enter,
    scene_view_enter,
    scene_fields_enter,
    scene_action_enter,
    scene_number_enter,
    scene_text_enter,
    scene_bytes_enter,
    scene_enum_enter,
    scene_tags_enter,
    scene_result_enter,
    opt_scene_remote_on_enter,
};

static bool (*const opt_on_event[])(void*, SceneManagerEvent) = {
    scene_start_event,
    scene_read_event,
    scene_write_event,
    scene_view_event,
    scene_fields_event,
    scene_action_event,
    scene_number_event,
    scene_text_event,
    scene_bytes_event,
    scene_enum_event,
    scene_tags_event,
    scene_result_event,
    opt_scene_remote_on_event,
};

static void (*const opt_on_exit[])(void*) = {
    scene_start_exit,
    scene_nfc_exit,
    scene_nfc_exit,
    scene_view_exit,
    noop_exit,
    noop_exit,
    noop_exit,
    scene_text_exit,
    noop_exit,
    noop_exit,
    scene_tags_exit,
    scene_result_exit,
    opt_scene_remote_on_exit,
};

const SceneManagerHandlers opt_scene_handlers = {
    .on_enter_handlers = opt_on_enter,
    .on_event_handlers = opt_on_event,
    .on_exit_handlers = opt_on_exit,
    .scene_num = OptSceneCount,
};
