#pragma once
/* Minimal UI translation layer (English / German). Static tables, no heap.
 * Only user visible UI texts go through here. Data written to tags/files and
 * the PC remote protocol strings are never translated. */
#include <stdint.h>
#include <stdbool.h>

typedef enum {
    OptLangEn,
    OptLangDe,
    OptLangCount,
} OptLang;

typedef enum {
    /* main menu */
    S_MenuRead,
    S_MenuView,
    S_MenuEditMain,
    S_MenuEditAux,
    S_MenuWrite,
    S_MenuNew,
    S_MenuSave,
    S_MenuLoad,
    S_MenuLanguage,
    S_NoDataTitle,
    S_NoDataMsg,
    /* read / write popups */
    S_HoldTag,
    S_Reading,
    S_Writing,
    S_ReadNoOptFmt, /* "%s ..." */
    S_WriteOk,
    S_WriteFailed,
    /* view */
    S_RemainingFmt, /* "%s / %s g" */
    S_SecMaterial,
    S_SecUsage,
    S_Empty,
    /* field list */
    S_HdrMain,
    S_HdrAux,
    S_SizeCapFmt, /* "%u / %u" */
    S_SizeFmt, /* "%u" */
    S_UnknownKeyFmt, /* "%lu" */
    S_Edit,
    S_DeleteField,
    S_DateFmt, /* "%s YYYYMMDD" */
    S_InvalidDate,
    S_InvalidDateMsg,
    S_FileName,
    S_InvalidNumber,
    S_DigitsOnly,
    S_NumberExample,
    S_InvalidLab,
    S_InvalidLabMsg,
    S_On,
    S_None,
    S_SelectedFmt, /* "%u" */
    /* opt_app.c */
    S_ErrNoCC,
    S_ErrNoNdef,
    S_ErrNoRecord,
    S_ErrBadMeta,
    S_ErrUnknown,
    S_ErrMainCbor,
    S_ErrLayoutInit,
    S_ErrMainTooBig,
    S_ErrAuxTooBig,
    S_SaveFailed,
    S_Saved,
    S_LoadFailed,
    S_ReadFileFailed,
    S_NoOpt,
    /* opt_nfc.c (write results) */
    S_NfcGeometryFmt, /* "%u %u" */
    S_NfcReadMem,
    S_NfcTooSmallFmt, /* "%u" */
    S_NfcMainBigFmt, /* "%u" */
    S_NfcAuxBigFmt, /* "%u" */
    S_NfcLockedFmt, /* "%u" */
    S_NfcTagErrFmt, /* "%u 0x%02X" */
    S_NfcErrFmt, /* "%u %d" */
    S_NfcVerifyFmt, /* "%u" */
    S_NfcWrittenFmt, /* "%u" */
    S_NfcUpToDate,
    S_NfcFormatted,
    S_NfcUuidDropped,
    S_NfcAuxSkipped,
    /* PC mode (screen only) */
    S_PcHeader,
    S_PcMenuRead,
    S_PcMenuWrite,
    S_PcWaitPc,
    S_PcNoAnswer,
    S_PcAskHeader,
    S_PcAskText,
    S_PcNo,
    S_PcYes,
    S_PcCancelled,
    S_PcRead,
    S_PcWrite,
    S_PcTagRead,
    S_PcWriteOk,
    S_PcWriteFailed,
    S_ExitHeader,
    S_ExitText,
    S_Count,
} OptStr;

OptLang opt_lang_get(void);
void opt_lang_set(OptLang lang);

/* text in the current UI language */
const char* opt_tr(OptStr id);
/* text in an explicit language */
const char* opt_tr_lang(OptLang lang, OptStr id);

/* settings file (language), default English if missing/invalid */
void opt_settings_load(void);
bool opt_settings_save(void);
