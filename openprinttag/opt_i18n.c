#include "opt_i18n.h"
#include "opt_app.h"
#include <storage/storage.h>
#include <flipper_format/flipper_format.h>

#define OPT_SETTINGS_PATH    OPT_APP_FOLDER "/.settings.txt"
#define OPT_SETTINGS_TYPE    "OpenPrintTag Settings"
#define OPT_SETTINGS_VERSION 1

static OptLang g_lang = OptLangEn;

/* German texts: the Flipper fonts have no umlauts, so ae/oe/ue/ss are used. */
static const char* const opt_strings[OptLangCount][S_Count] = {
    [OptLangEn] =
        {
            [S_MenuRead] = "Read tag",
            [S_MenuView] = "View data",
            [S_MenuEditMain] = "Edit material (main)",
            [S_MenuEditAux] = "Edit usage (aux)",
            [S_MenuWrite] = "Write to tag",
            [S_MenuNew] = "New empty data",
            [S_MenuSave] = "Save to file",
            [S_MenuLoad] = "Load file",
            [S_MenuLanguage] = "Language: English",
            [S_NoDataTitle] = "No data",
            [S_NoDataMsg] = "Read a tag, load a file\nor create new data first.",
            [S_HoldTag] = "Hold the spool tag\nto the back of\nthe Flipper",
            [S_Reading] = "Reading NFC-V tag",
            [S_Writing] = "Writing NFC-V tag",
            [S_ReadNoOptFmt] = "%s\n\nUse 'New empty data'\nand 'Write' to format it.",
            [S_WriteOk] = "Write OK",
            [S_WriteFailed] = "Write failed",
            [S_RemainingFmt] = "Remaining: %s / %s g\n",
            [S_SecMaterial] = "Material",
            [S_SecUsage] = "Usage (aux)",
            [S_Empty] = "(empty)\n",
            [S_HdrMain] = "Material (main)",
            [S_HdrAux] = "Usage (aux)",
            [S_SizeCapFmt] = "[Size %u / %u bytes]",
            [S_SizeFmt] = "[Size %u bytes]",
            [S_UnknownKeyFmt] = "Unknown key %lu",
            [S_Edit] = "Edit",
            [S_DeleteField] = "Delete field",
            [S_DateFmt] = "%s YYYYMMDD",
            [S_InvalidDate] = "Invalid date",
            [S_InvalidDateMsg] = "Use YYYYMMDD,\ne.g. 20261205",
            [S_FileName] = "File name",
            [S_InvalidNumber] = "Invalid number",
            [S_DigitsOnly] = "Digits only",
            [S_NumberExample] = "Example: 1.24",
            [S_InvalidLab] = "Invalid Lab",
            [S_InvalidLabMsg] = "Three numbers:\nL a b, e.g. 50 11.3 -4",
            [S_On] = "ON",
            [S_None] = "(none)",
            [S_SelectedFmt] = "%u selected",
            [S_ErrNoCC] = "No NDEF capability\ncontainer (blank tag?)",
            [S_ErrNoNdef] = "No NDEF message",
            [S_ErrNoRecord] = "No OpenPrintTag record\nin NDEF message",
            [S_ErrBadMeta] = "Broken OpenPrintTag\nmeta section",
            [S_ErrUnknown] = "Unknown error",
            [S_ErrMainCbor] = "Main section is not\nvalid CBOR",
            [S_ErrLayoutInit] = "Layout init failed",
            [S_ErrMainTooBig] = "Main data too big",
            [S_ErrAuxTooBig] = "Aux data too big",
            [S_SaveFailed] = "Save failed",
            [S_Saved] = "Saved",
            [S_LoadFailed] = "Load failed",
            [S_ReadFileFailed] = "Could not read file",
            [S_NoOpt] = "No OpenPrintTag",
            [S_NfcGeometryFmt] = "Unsupported tag geometry\n(%u blocks x %u B)",
            [S_NfcReadMem] = "Could not read tag memory",
            [S_NfcTooSmallFmt] = "Tag too small (%u B)",
            [S_NfcMainBigFmt] = "Main data too big for\nregion (%u B).",
            [S_NfcAuxBigFmt] = "Aux data too big for\nregion (%u B).",
            [S_NfcLockedFmt] = "Block %u is locked.\nNothing more written.",
            [S_NfcTagErrFmt] = "Write block %u failed\ntag error 0x%02X\n(locked/password?)",
            [S_NfcErrFmt] = "Write block %u failed\n(err %d). Hold tag still.",
            [S_NfcVerifyFmt] = "Verify of block %u failed",
            [S_NfcWrittenFmt] = "%u block(s) written\nand verified.",
            [S_NfcUpToDate] = "Tag already up to date.",
            [S_NfcFormatted] = "\nTag was formatted.",
            [S_NfcUuidDropped] = "\nInstance UUID removed.",
            [S_NfcAuxSkipped] = "\nNo aux region: aux skipped",
            [S_PcHeader] = "OpenPrintTag PC mode",
            [S_PcMenuRead] = "Read tag",
            [S_PcMenuWrite] = "Write tag",
            [S_PcWaitPc] = "Asking the PC...\nBack = cancel",
            [S_PcNoAnswer] = "PC did not answer.\nBack = menu",
            [S_PcAskHeader] = "Write tag?",
            [S_PcAskText] = "Overwrites the tag with\nthe data from the PC.\nCannot be undone!",
            [S_PcNo] = "No",
            [S_PcYes] = "Yes",
            [S_PcCancelled] = "Cancelled.\nBack = menu",
            [S_PcRead] = "READ\nHold tag to the back",
            [S_PcWrite] = "WRITE\nHold tag to the back",
            [S_PcTagRead] = "Tag read, sent to PC.\nBack = menu",
            [S_PcWriteOk] = "Write OK.\nBack = menu",
            [S_PcWriteFailed] = "Write FAILED.\nBack = menu",
            [S_ExitHeader] = "Exit app?",
            [S_ExitText] = "Data not saved or\nwritten is lost.",
        },
    [OptLangDe] =
        {
            [S_MenuRead] = "Tag lesen",
            [S_MenuView] = "Daten anzeigen",
            [S_MenuEditMain] = "Material bearb. (main)",
            [S_MenuEditAux] = "Nutzung bearb. (aux)",
            [S_MenuWrite] = "Auf Tag schreiben",
            [S_MenuNew] = "Neue leere Daten",
            [S_MenuSave] = "In Datei speichern",
            [S_MenuLoad] = "Datei laden",
            [S_MenuLanguage] = "Sprache: Deutsch",
            [S_NoDataTitle] = "Keine Daten",
            [S_NoDataMsg] = "Erst Tag lesen, Datei\nladen oder neue\nDaten anlegen.",
            [S_HoldTag] = "Spulen-Tag an die\nRueckseite des\nFlippers halten",
            [S_Reading] = "Lese NFC-V-Tag",
            [S_Writing] = "Schreibe NFC-V-Tag",
            [S_ReadNoOptFmt] = "%s\n\nMit 'Neue leere Daten'\n+ 'Schreiben' formatieren.",
            [S_WriteOk] = "Schreiben OK",
            [S_WriteFailed] = "Schreibfehler",
            [S_RemainingFmt] = "Rest: %s / %s g\n",
            [S_SecMaterial] = "Material",
            [S_SecUsage] = "Nutzung (aux)",
            [S_Empty] = "(leer)\n",
            [S_HdrMain] = "Material (main)",
            [S_HdrAux] = "Nutzung (aux)",
            [S_SizeCapFmt] = "[Groesse %u / %u Bytes]",
            [S_SizeFmt] = "[Groesse %u Bytes]",
            [S_UnknownKeyFmt] = "Unbek. Feld %lu",
            [S_Edit] = "Bearbeiten",
            [S_DeleteField] = "Feld loeschen",
            [S_DateFmt] = "%s JJJJMMTT",
            [S_InvalidDate] = "Ungueltiges Datum",
            [S_InvalidDateMsg] = "Format JJJJMMTT,\nz.B. 20261205",
            [S_FileName] = "Dateiname",
            [S_InvalidNumber] = "Ungueltige Zahl",
            [S_DigitsOnly] = "Nur Ziffern",
            [S_NumberExample] = "Beispiel: 1.24",
            [S_InvalidLab] = "Lab ungueltig",
            [S_InvalidLabMsg] = "Drei Zahlen:\nL a b, z.B. 50 11.3 -4",
            [S_On] = "AN",
            [S_None] = "(keine)",
            [S_SelectedFmt] = "%u gewaehlt",
            [S_ErrNoCC] = "Kein NDEF Capability\nContainer (leer?)",
            [S_ErrNoNdef] = "Keine NDEF-Nachricht",
            [S_ErrNoRecord] = "Kein OpenPrintTag-\nEintrag in NDEF",
            [S_ErrBadMeta] = "Defekte OpenPrintTag-\nMeta-Sektion",
            [S_ErrUnknown] = "Unbekannter Fehler",
            [S_ErrMainCbor] = "Main-Sektion ist\nkein gueltiges CBOR",
            [S_ErrLayoutInit] = "Layout-Init fehlgeschl.",
            [S_ErrMainTooBig] = "Main-Daten zu gross",
            [S_ErrAuxTooBig] = "Aux-Daten zu gross",
            [S_SaveFailed] = "Speicherfehler",
            [S_Saved] = "Gespeichert",
            [S_LoadFailed] = "Ladefehler",
            [S_ReadFileFailed] = "Datei nicht lesbar",
            [S_NoOpt] = "Kein OpenPrintTag",
            [S_NfcGeometryFmt] = "Tag-Geometrie nicht\nunterstuetzt\n(%u Bloecke x %u B)",
            [S_NfcReadMem] = "Tag-Speicher nicht\nlesbar",
            [S_NfcTooSmallFmt] = "Tag zu klein (%u B)",
            [S_NfcMainBigFmt] = "Main-Daten zu gross\nfuer Bereich (%u B).",
            [S_NfcAuxBigFmt] = "Aux-Daten zu gross\nfuer Bereich (%u B).",
            [S_NfcLockedFmt] = "Block %u gesperrt.\nNichts mehr geschrieben.",
            [S_NfcTagErrFmt] = "Block %u schreiben\nfehlgeschl. Fehler 0x%02X\n(gesperrt/Passwort?)",
            [S_NfcErrFmt] = "Block %u schreiben\nfehlgeschl. (Fehler %d)\nTag ruhig halten.",
            [S_NfcVerifyFmt] = "Pruefung Block %u\nfehlgeschlagen",
            [S_NfcWrittenFmt] = "%u Block/Bloecke\ngeschrieben+geprueft.",
            [S_NfcUpToDate] = "Tag ist bereits aktuell.",
            [S_NfcFormatted] = "\nTag wurde formatiert.",
            [S_NfcUuidDropped] = "\nInstance UUID entfernt.",
            [S_NfcAuxSkipped] = "\nKein Aux: uebersprungen",
            [S_PcHeader] = "OpenPrintTag PC-Modus",
            [S_PcMenuRead] = "Tag lesen",
            [S_PcMenuWrite] = "Tag schreiben",
            [S_PcWaitPc] = "Frage PC an...\nZurueck = Abbruch",
            [S_PcNoAnswer] = "PC antwortet nicht.\nZurueck = Menue",
            [S_PcAskHeader] = "Tag schreiben?",
            [S_PcAskText] = "Ueberschreibt den Tag mit\nden Daten vom PC.\nNicht umkehrbar!",
            [S_PcNo] = "Nein",
            [S_PcYes] = "Ja",
            [S_PcCancelled] = "Abgebrochen.\nZurueck = Menue",
            [S_PcRead] = "LESEN\nTag an Rueckseite",
            [S_PcWrite] = "SCHREIBEN\nTag an Rueckseite",
            [S_PcTagRead] = "Tag gelesen, an PC.\nZurueck = Menue",
            [S_PcWriteOk] = "Schreiben OK.\nZurueck = Menue",
            [S_PcWriteFailed] = "Schreibfehler.\nZurueck = Menue",
            [S_ExitHeader] = "App beenden?",
            [S_ExitText] = "Nicht Gespeichertes\ngeht verloren.",
        },
};

OptLang opt_lang_get(void) {
    return g_lang;
}

void opt_lang_set(OptLang lang) {
    g_lang = lang < OptLangCount ? lang : OptLangEn;
}

const char* opt_tr_lang(OptLang lang, OptStr id) {
    if(id >= S_Count) return "";
    if(lang >= OptLangCount) lang = OptLangEn;
    const char* s = opt_strings[lang][id];
    if(!s) s = opt_strings[OptLangEn][id];
    return s ? s : "";
}

const char* opt_tr(OptStr id) {
    return opt_tr_lang(g_lang, id);
}

static const char* const lang_codes[OptLangCount] = {"en", "de"};

void opt_settings_load(void) {
    g_lang = OptLangEn;
    Storage* storage = furi_record_open(RECORD_STORAGE);
    FlipperFormat* ff = flipper_format_file_alloc(storage);
    FuriString* tmp = furi_string_alloc();
    do {
        if(!flipper_format_file_open_existing(ff, OPT_SETTINGS_PATH)) break;
        uint32_t version = 0;
        if(!flipper_format_read_header(ff, tmp, &version)) break;
        if(furi_string_cmp_str(tmp, OPT_SETTINGS_TYPE) || version != OPT_SETTINGS_VERSION) break;
        if(!flipper_format_read_string(ff, "Language", tmp)) break;
        for(int i = 0; i < OptLangCount; i++)
            if(furi_string_cmp_str(tmp, lang_codes[i]) == 0) g_lang = (OptLang)i;
    } while(false);
    furi_string_free(tmp);
    flipper_format_free(ff);
    furi_record_close(RECORD_STORAGE);
}

bool opt_settings_save(void) {
    Storage* storage = furi_record_open(RECORD_STORAGE);
    storage_simply_mkdir(storage, OPT_APP_FOLDER);
    FlipperFormat* ff = flipper_format_file_alloc(storage);
    bool ok = flipper_format_file_open_always(ff, OPT_SETTINGS_PATH) &&
              flipper_format_write_header_cstr(ff, OPT_SETTINGS_TYPE, OPT_SETTINGS_VERSION) &&
              flipper_format_write_string_cstr(ff, "Language", lang_codes[g_lang]);
    flipper_format_free(ff);
    furi_record_close(RECORD_STORAGE);
    return ok;
}
