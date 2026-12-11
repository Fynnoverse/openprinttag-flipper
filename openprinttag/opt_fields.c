#include "opt_fields.h"
#include "opt_i18n.h"
#include <stdio.h>
#include <string.h>

#include <datetime/datetime.h>

#define ARRAY_LEN(a) (sizeof(a) / sizeof((a)[0]))

static const char* const material_class_names[] = {"FFF (filament)", "SLA (resin)"};
static const char* const material_class_names_de[] = {"FFF (Filament)", "SLA (Harz)"};
const OptEnum opt_enum_material_class = {
    ARRAY_LEN(material_class_names),
    material_class_names,
    material_class_names_de};

static const char* const write_protection_names[] = {"no", "irreversible", "protect_page_unlockable"};
static const OptEnum enum_write_protection = {ARRAY_LEN(write_protection_names), write_protection_names, NULL};

static const char* const material_type_names[] = {
    "PLA",  "PETG", "TPU",  "ABS",  "ASA",  "PC",   "PCTG", "PP",  "PA6",  "PA11", "PA12",
    "PA66", "CPE",  "TPE",  "HIPS", "PHA",  "PET",  "PEI",  "PBT", "PVB",  "PVA",  "PEKK",
    "PEEK", "BVOH", "TPC",  "PPS",  "PPSU", "PVC",  "PEBA", "PVDF", "PPA", "PCL",  "PES",
    "PMMA", "POM",  "PPE",  "PS",   "PSU",  "TPI",  "SBS",  "OBC", "EVA",  "PA612",
};
static const OptEnum enum_material_type = {ARRAY_LEN(material_type_names), material_type_names, NULL};

static const char* const tag_names[] = {
    "filtration_recommended",
    "biocompatible",
    "antibacterial",
    "air_filtering",
    "abrasive",
    "foaming",
    "self_extinguishing",
    "paramagnetic",
    "radiation_shielding",
    "high_temperature",
    "esd_safe",
    "conductive",
    "blend",
    "water_soluble",
    "ipa_soluble",
    "limonene_soluble",
    "matte",
    "silk",
    NULL, /* 18 deprecated */
    "translucent",
    "transparent",
    "iridescent",
    "pearlescent",
    "glitter",
    "glow_in_the_dark",
    "neon",
    "illuminescent_color_change",
    "temperature_color_change",
    "gradual_color_change",
    "coextruded",
    "contains_carbon",
    "contains_carbon_fiber",
    "contains_carbon_nano_tubes",
    "contains_glass",
    "contains_glass_fiber",
    "contains_kevlar",
    "contains_stone",
    "contains_magnetite",
    "contains_organic_material",
    "contains_cork",
    "contains_wax",
    "contains_wood",
    "contains_bamboo",
    "contains_pine",
    "contains_ceramic",
    "contains_boron_carbide",
    "contains_metal",
    "contains_bronze",
    "contains_iron",
    "contains_steel",
    "contains_silver",
    "contains_copper",
    "contains_aluminium",
    "contains_brass",
    "contains_tungsten",
    "imitates_wood",
    "imitates_metal",
    "imitates_marble",
    "imitates_stone",
    "lithophane",
    "recycled",
    "home_compostable",
    "industrially_compostable",
    "bio_based",
    "low_outgassing",
    "without_pigments",
    "contains_algae",
    "castable",
    "contains_ptfe",
    "limited_edition",
    "emi_shielding",
    "high_speed",
    "contains_graphene",
    "uv_resistant",
    "acetone_soluble",
};
static const OptEnum enum_tags = {ARRAY_LEN(tag_names), tag_names, NULL};

static const char* const cert_names[] = {"ul_2818", "ul_94_v0", "ul_2904"};
static const OptEnum enum_certs = {ARRAY_LEN(cert_names), cert_names, NULL};

const OptFieldDef opt_main_defs[] = {
    {8, "Material class", "Materialklasse", FtEnum, 0, NULL, &opt_enum_material_class},
    {9, "Material type", "Materialtyp", FtEnum, 0, NULL, &enum_material_type},
    {10, "Material name", "Materialname", FtText, 63, NULL, NULL},
    {11, "Brand name", "Marke", FtText, 31, NULL, NULL},
    {52, "Material abbrev.", "Kuerzel", FtText, 7, NULL, NULL},
    {19, "Primary color", "Hauptfarbe", FtColor, 0, NULL, NULL},
    {20, "Secondary color 0", "Zweitfarbe 1", FtColor, 0, NULL, NULL},
    {21, "Secondary color 1", "Zweitfarbe 2", FtColor, 0, NULL, NULL},
    {22, "Secondary color 2", "Zweitfarbe 3", FtColor, 0, NULL, NULL},
    {23, "Secondary color 3", "Zweitfarbe 4", FtColor, 0, NULL, NULL},
    {24, "Secondary color 4", "Zweitfarbe 5", FtColor, 0, NULL, NULL},
    {59, "Primary color Lab", "Hauptfarbe Lab", FtLab, 3, NULL, NULL},
    {60, "Primary color RAL", "RAL-Code", FtText, 16, NULL, NULL},
    {27, "Transmission dist.", "Transmission dist.", FtNum, 0, "TD", NULL},
    {28, "Tags", "Eigenschaften", FtEnumArray, 16, NULL, &enum_tags},
    {16, "Nominal weight", "Nettogewicht nom.", FtNum, 0, "g", NULL},
    {17, "Actual weight", "Nettogewicht tats.", FtNum, 0, "g", NULL},
    {18, "Empty spool weight", "Leergewicht Spule", FtNum, 0, "g", NULL},
    {53, "Nominal length", "Laenge nominal", FtNum, 0, "mm", NULL},
    {54, "Actual length", "Laenge tatsaechl.", FtNum, 0, "mm", NULL},
    {29, "Density", "Dichte", FtNum, 0, "g/cm3", NULL},
    {30, "Filament diameter", "Filamentdurchm.", FtNum, 0, "mm", NULL},
    {33, "Min nozzle diam.", "Min. Duesendurchm.", FtNum, 0, "mm", NULL},
    {34, "Min print temp", "Drucktemp. min", FtInt, 0, "C", NULL},
    {35, "Max print temp", "Drucktemp. max", FtInt, 0, "C", NULL},
    {36, "Preheat temp", "Vorheiztemp.", FtInt, 0, "C", NULL},
    {37, "Min bed temp", "Betttemp. min", FtInt, 0, "C", NULL},
    {38, "Max bed temp", "Betttemp. max", FtInt, 0, "C", NULL},
    {39, "Min chamber temp", "Kammertemp. min", FtInt, 0, "C", NULL},
    {40, "Max chamber temp", "Kammertemp. max", FtInt, 0, "C", NULL},
    {41, "Chamber temp", "Kammertemp.", FtInt, 0, "C", NULL},
    {57, "Drying temp", "Trocknungstemp.", FtInt, 0, "C", NULL},
    {58, "Drying time", "Trocknungsdauer", FtInt, 0, "min", NULL},
    {31, "Hardness Shore A", "Haerte Shore A", FtInt, 0, NULL, NULL},
    {32, "Hardness Shore D", "Haerte Shore D", FtInt, 0, NULL, NULL},
    {42, "Spool width", "Spulenbreite", FtInt, 0, "mm", NULL},
    {43, "Spool outer diam.", "Spule Aussen-Durchm.", FtInt, 0, "mm", NULL},
    {44, "Spool inner diam.", "Spule Innen-Durchm.", FtInt, 0, "mm", NULL},
    {45, "Spool hole diam.", "Spule Loch-Durchm.", FtInt, 0, "mm", NULL},
    {14, "Manufactured", "Herstellungsdatum", FtTime, 0, NULL, NULL},
    {15, "Expires", "Ablaufdatum", FtTime, 0, NULL, NULL},
    {4, "GTIN / EAN", "GTIN / EAN", FtBigInt, 0, NULL, NULL},
    {55, "Country of origin", "Herkunftsland", FtText, 2, NULL, NULL},
    {56, "Certifications", "Zertifizierungen", FtEnumArray, 8, NULL, &enum_certs},
    {13, "Write protection", "Schreibschutz", FtEnum, 0, NULL, &enum_write_protection},
    {5, "Brand instance ID", "Herst.-ID Exemplar", FtText, 16, NULL, NULL},
    {6, "Brand package ID", "Herst.-ID Produkt", FtText, 16, NULL, NULL},
    {7, "Brand material ID", "Herst.-ID Material", FtText, 16, NULL, NULL},
    {0, "Instance UUID", "Instance UUID", FtUuid, 0, NULL, NULL},
    {1, "Package UUID", "Package UUID", FtUuid, 0, NULL, NULL},
    {2, "Material UUID", "Material UUID", FtUuid, 0, NULL, NULL},
    {3, "Brand UUID", "Brand UUID", FtUuid, 0, NULL, NULL},
    {46, "Viscosity 18C", "Viskositaet 18C", FtNum, 0, "mPa.s", NULL},
    {47, "Viscosity 25C", "Viskositaet 25C", FtNum, 0, "mPa.s", NULL},
    {48, "Viscosity 40C", "Viskositaet 40C", FtNum, 0, "mPa.s", NULL},
    {49, "Viscosity 60C", "Viskositaet 60C", FtNum, 0, "mPa.s", NULL},
    {50, "Container volume", "Behaeltervolumen", FtNum, 0, "ml", NULL},
    {51, "Cure wavelength", "Aushaerte-Wellenl.", FtInt, 0, "nm", NULL},
};
const size_t opt_main_defs_count = ARRAY_LEN(opt_main_defs);

const OptFieldDef opt_aux_defs[] = {
    {0, "Consumed weight", "Verbrauchtes Gew.", FtNum, 0, "g", NULL},
    {1, "Workgroup", "Arbeitsgruppe", FtText, 8, NULL, NULL},
    {4, "Storage location", "Lagerort", FtText, 8, NULL, NULL},
    {5, "Purchase time", "Kaufdatum", FtTime, 0, NULL, NULL},
    {6, "Purchase price", "Kaufpreis", FtNum, 0, NULL, NULL},
    {7, "Purchase currency", "Waehrung", FtText, 3, NULL, NULL},
    {3, "Last stir time", "Zuletzt umgeruehrt", FtTime, 0, NULL, NULL},
    {2, "GP range user", "GP-Bereich Nutzer", FtText, 8, NULL, NULL},
};
const size_t opt_aux_defs_count = ARRAY_LEN(opt_aux_defs);

const OptFieldDef* opt_defs(OptSecId sec, size_t* count) {
    if(sec == OptSecMain) {
        *count = opt_main_defs_count;
        return opt_main_defs;
    }
    *count = opt_aux_defs_count;
    return opt_aux_defs;
}

const OptFieldDef* opt_find_def(OptSecId sec, uint32_t key) {
    size_t n;
    const OptFieldDef* d = opt_defs(sec, &n);
    for(size_t i = 0; i < n; i++)
        if(d[i].key == key) return &d[i];
    return NULL;
}

const char* opt_enum_name(const OptEnum* en, int64_t v) {
    if(!en || v < 0 || v >= en->count) return NULL;
    return en->names[v];
}

const char* opt_def_name(const OptFieldDef* def) {
    if(opt_lang_get() == OptLangDe && def->name_de) return def->name_de;
    return def->name;
}

const char* opt_enum_label(const OptEnum* en, int64_t v) {
    if(!en || v < 0 || v >= en->count) return NULL;
    if(opt_lang_get() == OptLangDe && en->names_de && en->names_de[v]) return en->names_de[v];
    return en->names[v];
}

/* ---- number formatting without relying on printf float support ---- */
static void fmt_i64(char* out, size_t n, int64_t v) {
    char tmp[24];
    int p = 0;
    bool neg = v < 0;
    uint64_t u = neg ? (uint64_t)(-(v + 1)) + 1 : (uint64_t)v;
    do {
        tmp[p++] = (char)('0' + u % 10);
        u /= 10;
    } while(u && p < 22);
    size_t o = 0;
    if(neg && o + 1 < n) out[o++] = '-';
    while(p && o + 1 < n)
        out[o++] = tmp[--p];
    out[o] = 0;
}

void opt_fmt_int(char* out, size_t n, int64_t v) {
    fmt_i64(out, n, v);
}

void opt_fmt_number(char* out, size_t n, double v) {
    if(!opt_is_finite(v) || opt_fabs(v) > (double)9.0e12) {
        snprintf(out, n, "?");
        return;
    }
    bool neg = v < 0;
    double a = opt_fabs(v);
    int64_t scaled = (int64_t)(a * (double)1000.0 + (double)0.5);
    int64_t ip = scaled / 1000;
    int frac = (int)(scaled % 1000);
    char ibuf[24];
    fmt_i64(ibuf, sizeof(ibuf), ip);
    if(frac == 0) {
        snprintf(out, n, "%s%s", neg ? "-" : "", ibuf);
        return;
    }
    char fbuf[4] = {(char)('0' + frac / 100), (char)('0' + (frac / 10) % 10), (char)('0' + frac % 10), 0};
    for(int i = 2; i > 0 && fbuf[i] == '0'; i--)
        fbuf[i] = 0;
    snprintf(out, n, "%s%s.%s", neg ? "-" : "", ibuf, fbuf);
}

static void fmt_hex(char* out, size_t n, const uint8_t* d, size_t len) {
    size_t o = 0;
    for(size_t i = 0; i < len && o + 3 <= n; i++)
        o += snprintf(out + o, n - o, "%02X", d[i]);
    if(o < n) out[o] = 0;
}

void opt_format_value(const OptFieldDef* def, const OptField* f, char* out, size_t n, bool full) {
    out[0] = 0;
    if(!f) {
        snprintf(out, n, "-");
        return;
    }
    char num[32];
    OptFieldType t = def ? def->type : FtNum;

    if(f->type == OptValRaw) {
        snprintf(out, n, "<cbor %u B>", f->len);
        return;
    }
    if(f->type == OptValInt || f->type == OptValFloat) {
        double v = opt_field_as_double(f);
        if(t == FtEnum && f->type == OptValInt) {
            const char* nm = opt_enum_label(def->en, f->i);
            if(nm)
                snprintf(out, n, "%s", nm);
            else {
                fmt_i64(num, sizeof(num), f->i);
                snprintf(out, n, "#%s", num);
            }
            return;
        }
        if(t == FtTime && f->type == OptValInt && f->i >= 0 && f->i <= 0xFFFFFFFFll) {
            DateTime dt;
            datetime_timestamp_to_datetime((uint32_t)f->i, &dt);
            snprintf(out, n, "%04u-%02u-%02u", dt.year, dt.month, dt.day);
            return;
        }
        if(f->type == OptValInt)
            fmt_i64(num, sizeof(num), f->i);
        else
            opt_fmt_number(num, sizeof(num), v);
        if(def && def->unit)
            snprintf(out, n, "%s %s", num, def->unit);
        else
            snprintf(out, n, "%s", num);
        return;
    }
    if(f->type == OptValText) {
        snprintf(out, n, "%s", (const char*)f->buf);
        return;
    }
    if(f->type == OptValBytes) {
        if(t == FtColor && (f->len == 3 || f->len == 4)) {
            if(f->len == 4 && f->buf[3] != 0xFF)
                snprintf(out, n, "#%02X%02X%02X a%02X", f->buf[0], f->buf[1], f->buf[2], f->buf[3]);
            else
                snprintf(out, n, "#%02X%02X%02X", f->buf[0], f->buf[1], f->buf[2]);
            return;
        }
        if(t == FtUuid && f->len == 16 && full) {
            const uint8_t* b = f->buf;
            snprintf(
                out,
                n,
                "%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
                b[0], b[1], b[2], b[3], b[4], b[5], b[6], b[7],
                b[8], b[9], b[10], b[11], b[12], b[13], b[14], b[15]);
            return;
        }
        fmt_hex(out, n, f->buf, f->len);
        return;
    }
    if(f->type == OptValArray) {
        size_t o = 0;
        if(f->count == 0) {
            snprintf(out, n, "%s", opt_tr(S_None));
            return;
        }
        if(t == FtEnumArray && !full) {
            snprintf(out, n, opt_tr(S_SelectedFmt), f->count);
            return;
        }
        for(uint8_t i = 0; i < f->count && o + 2 < n; i++) {
            const char* nm = NULL;
            if(t == FtEnumArray && !((f->float_mask >> i) & 1))
                nm = opt_enum_label(def->en, (int64_t)f->items[i]);
            if(nm)
                snprintf(num, sizeof(num), "%s", nm);
            else
                opt_fmt_number(num, sizeof(num), f->items[i]);
            o += snprintf(out + o, n - o, "%s%s", i ? (t == FtEnumArray ? ", " : " ") : "", num);
        }
        return;
    }
}
