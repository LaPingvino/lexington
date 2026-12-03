package rules

import (
	"maps"
	"slices"
	"strings"
)

// The default configuration's languages, each in full. Where each word
// comes from is in docs/LANGUAGES.md; a word no source gave is marked
// there as Lexington's own choice.
//
// No language has its fade-in among its transitions (淡入, फ़ेड इन, פייד
// אין, F.I.): the line that opens a script is action, at the left
// margin, as Fountain reads FADE IN: and as Final Draft and the style
// guides set it; the fade out and the cuts stay transitions, on the right.

// english is Fountain's own language (fountain.io/syntax).
func english() Language {
	return Language{
		Scenes:         []string{"INT", "EXT", "EST", "INT./EXT", "INT/EXT", "EXT/INT", "EXT./INT", "I/E"},
		Matchup:        []string{"INT.", "EXT.", "INT./EXT.", "EXT./INT.", "EST."},
		Headings:       []string{},
		Settings:       []string{},
		Times:          []string{},
		Direction:      "ltr",
		Cues:           []string{CueForced, CueCaps},
		Extensions:     []string{"V.O.", "O.S.", "O.C.", "CONT'D", "CONT’D"},
		Shape:          Shape{Words: 4, Ends: ".!?"},
		Repeat:         2,
		TransitionEnds: []string{" TO:"},
		Transitions:    []string{},
		TitleKeys:      map[string]string{},
	}
}

// custom is what a language the default configuration does not have
// starts from: English's rules, without scene words of its own.
func custom() Language {
	l := english()
	l.Scenes, l.Matchup = nil, nil
	return l
}

// latin is a language written in capitals like English, with its own
// scene words and matchup.
func latin(scenes, matchup []string, extensions, transitions []string, ends ...string) Language {
	l := english()
	l.Scenes, l.Matchup = scenes, matchup
	if extensions != nil {
		l.Extensions = extensions
	}
	if transitions != nil {
		l.Transitions = transitions
	}
	if ends != nil {
		l.TransitionEnds = ends
	}
	return l
}

// offScreen is the extension of a voice off screen, as Dutch, German,
// French and Japanese scripts write it.
const offScreen = "OFF"

// noCaps are the cue rules of a language written without capitals
// (Joop, LOOP.md 2026-11-20): a name in the list, before a
// parenthetical, with an extension, or one that comes back; and caps,
// which never reads a name without capitals but keeps a Latin cue in
// capitals (ANNA in a Hebrew script) reading as before.
var noCaps = []string{CueForced, CueCaps, CueList, CueParenthetical, CueExtension, CueRepeat}

// hekaya is Hekaya's Arabic in full: its keywords.ts and spec v0.1
// (michaelkmalak/hekaya, MIT), with English Fountain beside it as
// Hekaya reads it too.
func hekaya() Language {
	return Language{
		Scenes: []string{"داخلي", "خارجي", "لقطة تأسيسية", "داخلي/خارجي", "خارجي/داخلي", "د/خ",
			"INT", "EXT", "EST", "INT./EXT", "INT/EXT", "EXT/INT", "EXT./INT", "I/E"},
		Matchup:   []string{"داخلي", "خارجي", "داخلي/خارجي", "خارجي/داخلي", "لقطة تأسيسية"},
		Headings:  []string{},
		Settings:  []string{},
		Times:     []string{"نهار", "ليل", "صباح", "مساء", "غروب", "فجر", "ظهر", "عصر", "منتصف الليل", "قبل الفجر", "بعد الغروب"},
		Direction: "rtl",
		Cues:      []string{CueForced, CueCaps, CueList},
		Extensions: []string{"صوت من خارج المشهد", "ص.خ", "خارج الشاشة", "خ.ش", "خارج الكادر", "تابع",
			"V.O.", "O.S.", "O.C.", "CONT'D"},
		Shape:          Shape{Words: 3, Ends: ".!?؟،؛:"},
		Repeat:         2,
		TransitionEnds: []string{" TO:"},
		Transitions: []string{
			"قطع", "قطع إلى", "قطع مباشر", "قطع مفاجئ", "قطع متطابق", "قطع قافز", "قطع خاطف",
			"تلاشي", "اختفاء تدريجي", "تلاشي إلى أسود", "تلاشي إلى أبيض", "تلاشي إلى",
			"مزج", "مزج إلى", "مزج متطابق", "ذوبان",
			"مسح", "مسح إلى", "وميض", "وميض إلى",
			"قزحية دخول", "قزحية خروج",
			"تداخل مع", "تجميد الكادر", "شاشة منقسمة", "تحول تدريجي", "انتقال",
			"عودة للمشهد", "عودة إلى",
		},
		TransitionMarks: "-:",
		Narrator:        "الراوي",
		TitleKeys: map[string]string{
			"العنوان": "Title", "سيناريو": "Author", "كتابة": "Author", "تأليف": "Author",
			"المصدر": "Source", "مسودة": "Draft", "تاريخ المسودة": "Draft date", "تاريخ": "Date",
			"التاريخ": "Date", "تواصل": "Contact", "بيانات الاتصال": "Contact", "حقوق النشر": "Copyright",
			"ملاحظات": "Notes",
		},
	}
}

// with is l with its headings' patterns and words, and its cue and
// transition words where given (nil keeps English's).
func (l Language) with(headings, settings, times, extensions, transitions, ends []string) Language {
	l.Headings, l.Settings, l.Times = headings, settings, times
	if extensions != nil {
		l.Extensions = extensions
	}
	if transitions != nil {
		l.Transitions = transitions
	}
	if ends != nil {
		l.TransitionEnds = ends
	}
	return l
}

// Hindi (docs/LANGUAGES.md, "Hindi"): scripts in Latin letters keep
// English Fountain's words (INT. MUMBAI APARTMENT - NIGHT, CUT TO:, V.O.)
// with the dialogue in Hindi; Devanagari scripts write the heading place
// first, inside/outside last ("शिक्षा अधिकारी का दफ़्तर (बाहरी कक्ष)/दिन/अंदर",
// NCERT's अभिव्यक्ति और माध्यम), "कट टू", "(डिजॉल्व टू)"; many keep INT./EXT.
// in English beside Devanagari dialogue. Each writes its own words and
// reads English's too (Joop, 2026-11-23): hi writes English Fountain's
// and reads all three; hi-Latn writes its Hindi in Latin letters (time
// words, title keys); hi-Deva its Devanagari.

// englishTimes are English's time words, as Hindi reads them;
// latinTimes the Hindi ones in Latin letters (Lexington's own spelling).
var (
	englishTimes = []string{"DAY", "NIGHT", "MORNING", "EVENING", "DUSK", "DAWN"}
	latinTimes   = []string{"DIN", "RAAT", "SUBAH", "SHAAM"}
)

// hindiLatin is Hindi in Latin letters: English Fountain with its Hindi
// time words and title keys first, English's read beside them.
func hindiLatin() Language {
	l := english()
	l.Times = slices.Concat(latinTimes, englishTimes)
	l.TitleKeys = maps.Clone(hindiLatinKeys)
	return l
}

// hindiLatinKeys are the title keys in Latin letters: the Devanagari
// ones written so (Lexington's own spelling).
var hindiLatinKeys = map[string]string{"Sheershak": "Title", "Shrey": "Credit", "Lekhak": "Author",
	"Pataktha": "Author", "Srot": "Source", "Masauda": "Draft", "Masaude ki tithi": "Draft date",
	"Tithi": "Date", "Sampark": "Contact", "Tippaniyan": "Notes"}

// devanagari are Devanagari Hindi's own words: scene words (with their
// dot, so a line starting "अंदर से…" stays action), the heading patterns,
// inside/outside and time words, extensions, transitions, title keys.
var devanagari = struct {
	scenes, matchup, headings, settings, times, extensions, transitions []string
	ends                                                                []string
	titleKeys                                                           map[string]string
}{
	scenes:   []string{"अंदर.", "बाहर.", "अंदर/बाहर.", "बाहर/अंदर."},
	matchup:  []string{"अंदर.", "बाहर.", "अंदर/बाहर.", "बाहर/अंदर.", ""},
	headings: []string{"{place}/{time}/{io}", "{place}/{time}/{io} {any}", "{n}. {place}/{time}/{io}", "{n}. {place}/{time}/{io} {any}"},
	settings: []string{"अंदर", "बाहर", "अंदर/बाहर", "बाहर/अंदर", "INT", "EXT", "INT.", "EXT."},
	times:    []string{"दिन", "रात", "सुबह", "शाम", "दोपहर"},
	// वॉयस ओवर first: New's template shows the first
	extensions: []string{"वॉयस ओवर", "वायस ओवर", "ऑफ़ स्क्रीन", "ऑफ स्क्रीन", "जारी"},
	// ending on a fade out: New's template closes with the last
	transitions: []string{"कट टू", "डिजॉल्व टू", "डिज़ॉल्व टू", "फेड आउट", "फ़ेड आउट"},
	ends:        []string{" TO:", " टू", " टू:"},
	titleKeys: map[string]string{"शीर्षक": "Title", "श्रेय": "Credit", "लेखक": "Author", "पटकथा": "Author",
		"स्रोत": "Source", "मसौदा": "Draft", "मसौदे की तिथि": "Draft date", "तिथि": "Date", "दिनांक": "Date",
		"संपर्क": "Contact", "टिप्पणियाँ": "Notes", "कॉपीराइट": "Copyright"},
}

// hindiDevanagari is Hindi in Devanagari: its own words, English
// Fountain's scene words, time words, extensions and " TO:" accepted
// after them (its title keys beside the standard ones every language
// reads); cues without capitals (a Latin name in capitals still is one).
func hindiDevanagari() Language {
	d := devanagari
	return Language{
		Scenes:          slices.Concat(d.scenes, english().Scenes),
		Matchup:         slices.Clone(d.matchup),
		Headings:        slices.Clone(d.headings),
		Settings:        slices.Clone(d.settings),
		Times:           slices.Concat(d.times, englishTimes),
		Direction:       "ltr",
		Cues:            slices.Clone(noCaps),
		Extensions:      slices.Concat(d.extensions, english().Extensions),
		Shape:           Shape{Words: 3, Ends: ".!?,;:।॥"},
		Repeat:          2,
		TransitionEnds:  slices.Clone(d.ends),
		Transitions:     slices.Clone(d.transitions),
		TransitionMarks: "():",
		TitleKeys:       maps.Clone(d.titleKeys),
	}
}

// hindi is Hindi as most scripts write it, English first: it writes
// English Fountain's words (INT. … - DAY, V.O., CUT TO:, FADE OUT., the
// standard title keys) and reads Hindi's in either script too, both
// mixed: Devanagari's rules (cues without capitals, its headings) with
// every word list English's first.
func hindi() Language {
	l := hindiDevanagari()
	l.Scenes = slices.Concat(english().Scenes, devanagari.scenes)
	l.Matchup = slices.Clone(english().Matchup)
	l.NewHeading = SceneForm
	l.Times = slices.Concat(englishTimes, latinTimes, devanagari.times)
	l.Extensions = slices.Concat(english().Extensions, devanagari.extensions)
	// FADE OUT. last: New's template closes with the last
	l.Transitions = append(slices.Clone(devanagari.transitions), "FADE OUT.")
	l.TitleKeys = map[string]string{}
	for _, k := range []string{"Title", "Credit", "Author", "Source", "Draft", "Draft date", "Date", "Contact", "Notes", "Copyright"} {
		l.TitleKeys[k] = k // written as they are
	}
	maps.Copy(l.TitleKeys, hindiLatinKeys)
	maps.Copy(l.TitleKeys, devanagari.titleKeys)
	return l
}

// none is an empty list: a field that has nothing, said so.
var none = []string{}

// defaultLanguages are the default configuration's languages. The
// sources of their words are in docs/LANGUAGES.md.
func defaultLanguages() map[string]Language {
	ar := hekaya()
	// real Arabic scripts also number the scene and end on time/setting:
	// "مشهد 12  خارج شقة إنجي/البسطة  ن/د", "مشهد (1)  غرفة الضيوف  ليل / داخلي"
	ar.Headings = []string{"مشهد {n} {place} {time}/{io}", "مشهد ({n}) {place} {time}/{io}"}
	ar.Settings = []string{"داخلي", "خارجي", "د", "خ"}
	ar.Times = []string{"نهار", "ليل", "ن", "ل", "صباح", "مساء", "غروب", "فجر", "ظهر", "عصر", "منتصف الليل", "قبل الفجر", "بعد الغروب"}
	ls := map[string]Language{
		"en": english(),
		// "1. INT - CASA DI MATILDE - CUCINA - GIORNO" (cinemaperlascuola), STACCO SU (Solinas)
		"it": latin([]string{"INT", "EST", "INT./EST", "INT/EST", "EST/INT", "EST./INT", "I/E"},
			[]string{"INT.", "EST.", "INT./EST.", "EST./INT.", ""}, nil, nil).with( // EST. is esterno
			[]string{"{n}. {io} {any}"}, none, []string{"GIORNO", "NOTTE"},
			[]string{"VOCE FUORI CAMPO", "CONTINUA", "SEGUE", "V.O.", "O.S.", "CONT'D"}, nil, []string{" TO:", " SU:", " SU"}),
		"nl": latin([]string{"BIN.", "BUI.", "BI.", "BU.", "OPEN.", "BIN./BUI", "BUI./BIN", "BIN/BUI", "BI/BU"},
			[]string{"BIN.", "BUI.", "BIN./BUI.", "BUI./BIN.", ""}, nil, nil).with(
			none, none, []string{"DAG", "NACHT", "SCHEMER"},
			[]string{offScreen, "O.S.", "V.O.", "VERVOLGT", "VERVOLG", "CONT'D"}, nil, []string{" TO:", " NAAR:"}),
		// "18. GERICHTSSAAL INNEN/TAG" (MURER), SCHNITT AUF: (de.wikibooks)
		"de": latin([]string{"INT", "EXT", "ETABL.", "INT./EXT", "INT/EXT", "EXT/INT", "EXT./INT", "I/E",
			"INNEN.", "AUSSEN."},
			[]string{"INT.", "EXT.", "INT./EXT.", "EXT./INT.", "ETABL."}, nil, nil).with(
			[]string{"{n}. {place} {io}/{time}", "{place} {io}/{time}"}, []string{"INNEN", "AUSSEN", "AUßEN", "INNEN/AUSSEN"},
			[]string{"TAG", "NACHT", "ABEND", "MORGEN"},
			[]string{"OFF", "ON", "FORTSETZUNG", "V.O.", "O.S.", "CONT'D"}, []string{"SCHNITT", "SCHNITT:"}, []string{" TO:", " AUF:"}),
		// "5 - CHU GRENOBLE – INT/JOUR" (Anatomie d'une chute), "SÉQUENCE 1 – INT. JOUR" (Quinzaine)
		"fr": latin([]string{"INT", "EXT", "INT./EXT", "INT/EXT", "EXT/INT", "EXT./INT", "I/E"},
			[]string{"INT.", "EXT.", "INT./EXT.", "EXT./INT.", ""}, nil, nil).with(
			// "12/INT-CHAMBRE DE JEAN-JOUR" (Haro, Écrire un scénario pour le cinéma)
			[]string{"{n} - {place} - {io}/{time}", "SÉQUENCE {n} - {io}. {time}", "{n}/{io}-{place}-{time}", "{io}-{place}-{time}"},
			[]string{"INT", "EXT", "EXT+INT", "INT+EXT"},
			[]string{"JOUR", "NUIT", "SOIR", "MATIN", "FIN DE JOURNÉE", "APRÈS-MIDI", "AUBE"},
			[]string{"OFF", "V.O.", "O.S.", "SUITE", "CONT'D"}, []string{"FONDU AU NOIR", "FONDU AU NOIR."}, nil),
		"eo": latin([]string{"EN.", "ENE.", "EKST.", "EK.", "EN/EKST", "EKST/EN", "EKST./EN", "EN./EKST"},
			[]string{"EN.", "EKST.", "EN./EKST.", "EKST./EN.", ""}, nil, nil).with(
			none, none, none, nil, nil, []string{" TO:", " AL:"}),
		// "1. НАТ. ГОРОДСКАЯ ПЛОЩАДЬ. НОЧЬ" (kinodramaturg)
		"ru": latin([]string{"ИНТ", "НАТ", "ИНТ/НАТ", "ИНТ./НАТ", "НАТ/ИНТ", "НАТ./ИНТ", "ЭКСТ", "И/Н", "Н/И"},
			[]string{"ИНТ.", "НАТ.", "ИНТ./НАТ.", "НАТ./ИНТ.", ""}, nil, nil).with(
			[]string{"{n}. {io} {any}"}, none, []string{"ДЕНЬ", "НОЧЬ"},
			[]string{"ЗА КАДРОМ", "ПРОДОЛЖАЕТ", "V.O.", "O.S.", "CONT'D"},
			[]string{"СМЕНА КАДРА", "ЗАТЕМНЕНИЕ", "НАПЛЫВ"}, []string{" TO:", " К:"}),
		"tok": latin([]string{"INSA.", "KON.", "INSA/KON", "I./K", "I/K", "KON/INSA", "K./I", "K/I"},
			[]string{"INSA.", "KON.", "INSA/KON.", "KON/INSA.", ""}, nil, nil).with(none, none, none, nil, nil, nil),
		"ar":      ar,
		"hi-Latn": hindiLatin(),
		"hi-Deva": hindiDevanagari(),
		"hi":      hindi(),
		// "1. חוץ. רחוב עם בניינים גבוהים - יום." (Israel Film Fund sample), "1. פנים. משרד דפנה – יום."
		// (dlg.co.il), דיזולב ל: / קאט ל (akolnoa); the dot is what real scripts write (docs/LANGUAGES.md)
		"he": {
			Scenes:          []string{"פנים.", "חוץ.", "פנים/חוץ", "חוץ/פנים"},
			Headings:        []string{"{n}. {io} {any}"},
			Settings:        none,
			Times:           []string{"יום", "לילה"},
			Matchup:         []string{"פנים.", "חוץ.", "פנים/חוץ", "חוץ/פנים", ""},
			Direction:       "rtl",
			Cues:            noCaps,
			Extensions:      []string{"V.O.", "O.S.", "CONT'D", "MORE"},
			Shape:           Shape{Words: 3, Ends: ".!?,;:"},
			Repeat:          2,
			TransitionEnds:  []string{" TO:", " ל:"},
			Transitions:     []string{"קאט ל", "קאט", "פייד אאוט"},
			TransitionMarks: ":",
			TitleKeys:       map[string]string{},
		},
		// "场景1  小区楼下  日  外" (XISU thesis), "13. 街道  黄昏  外  夏" (孔雀),
		// "1.日  外  清晨的田野间" (那山那人那狗), "1. 內景 阿強家客廳 夜" (Taiwan award
		// template), "場：1 景：捷運淡水站大廳" (Taiwan contest template)
		"zh": {
			Scenes:         []string{"内景", "外景", "内景/外景", "外景/内景", "內景", "內景/外景", "外景/內景"},
			Headings:       []string{"场景{n} {place} {time} {io}", "{n}. {place} {time} {io}", "{n}. {place} {time} {io} {any}", "{n}.{time} {io} {place}", "{n}. {io} {place} {time}", "場：{n} {any}", "场：{n} {any}"},
			Settings:       []string{"内", "外", "內", "内景", "外景", "內景", "内/外", "外/内"},
			Times:          []string{"日", "夜", "晨", "昏", "黄昏", "黃昏"},
			Matchup:        []string{"内景", "外景", "内景/外景", "外景/内景", ""},
			Direction:      "ltr",
			Cues:           noCaps,
			Extensions:     []string{"画外音", "畫外音", "画外", "OS", "VO", "V.O.", "O.S."},
			Shape:          Shape{Chars: 6, Ends: "。！？…，；：!?,;:"},
			Repeat:         2,
			TransitionEnds: []string{" TO:"},
			Transitions:    []string{"淡出", "淡出："},
			TitleKeys:      map[string]string{},
		},
		// Korean headings: "S#14. 지훈의 집 거실 (밤)", cues "상연 (E)", as a
		// web search summarised Korean drama scripts (not checked against
		// one); (F), (NA), F.I./F.O. and the rest are Lexington's own
		// (docs/LANGUAGES.md)
		"ko": {
			Scenes:         []string{"S#"},
			Headings:       []string{"S#{n}. {place} ({time})", "S#{n} {place} ({time})", "#{n}. {place} ({time})"},
			NewHeading:     "S#{n}. {place} ({time})",
			Settings:       none,
			Times:          []string{"낮", "밤", "아침", "저녁", "새벽", "오후", "오전"},
			Matchup:        []string{"", "", "", "", ""},
			Direction:      "ltr",
			Cues:           noCaps,
			Extensions:     []string{"E", "F", "NA", "NA.", "V.O.", "O.S.", "OFF"},
			Shape:          Shape{Words: 3, Ends: ".!?,;:…"},
			Repeat:         2,
			TransitionEnds: []string{" TO:"},
			Transitions:    []string{"F.O.", "디졸브", "컷"},
			TitleKeys:      map[string]string{},
		},
		// Japanese headings (hashira) start with a circle: ○走る阪堺電車・外観（朝）
		// (Sakai City), ○警察署・外観（夜） (ja.wikipedia 脚本)
		"ja": {
			Scenes:         []string{"○", "◯"},
			Headings:       none,
			NewHeading:     "○{place}（{time}）",
			Settings:       none,
			Times:          []string{"朝", "昼", "夕", "夜"},
			Matchup:        []string{"", "", "", "", ""},
			Direction:      "ltr",
			Cues:           noCaps,
			Extensions:     []string{"OFF", "M", "Ｍ", "N", "Ｎ", "ＯＦＦ", "V.O.", "O.S."},
			Shape:          Shape{Chars: 8, Ends: "。！？…、!?,"},
			Repeat:         2,
			TransitionEnds: []string{" TO:"},
			Transitions:    []string{"F・O", "Ｆ・Ｏ"},
			TitleKeys:      map[string]string{},
		},
	}
	ru := ls["ru"]
	ru.TransitionMarks = ".:" // ЗАТЕМНЕНИЕ., СМЕНА КАДРА:
	ls["ru"] = ru
	for k, keys := range titleKeys {
		l := ls[k]
		l.TitleKeys = maps.Clone(keys)
		ls[k] = l
	}
	for k, word := range narrators {
		l := ls[k]
		l.Narrator = word
		ls[k] = l
	}
	for k, l := range ls {
		ls[k] = l.clone()
	}
	return ls
}

// narrators are the languages' words for the narrator (Language.Narrator):
// Hindi's कथावाचक as docs/LANGUAGES.md writes its voice over's cue, the
// others Lexington's own, each language's usual word (a correction is
// welcome). Arabic's is in hekaya(); Hindi in Latin letters and hi, English
// first, write English's; toki pona has none (English's).
var narrators = map[string]string{
	"en": "NARRATOR", "nl": "VERTELLER", "de": "ERZÄHLER", "fr": "NARRATEUR", "it": "NARRATORE",
	"eo": "RAKONTANTO", "ru": "РАССКАЗЧИК", "he": "מספר", "zh": "旁白", "ja": "ナレーション", "ko": "내레이션",
	"hi-Deva": "कथावाचक",
}

// titleKeys are the languages' own title page keys, each the standard
// key it is; the standard keys (Title, Author…) are read in every
// language too. Arabic's are Hekaya's (hekaya()). Lexington's own
// choices, from no source (docs/LANGUAGES.md), each language's usual
// word for the field: a native reader's correction is welcome.
var titleKeys = map[string]map[string]string{
	"eo": {"Titolo": "Title", "Kredito": "Credit", "Aŭtoro": "Author", "Aŭtoroj": "Author", "Fonto": "Source",
		"Malneto": "Draft", "Dato de malneto": "Draft date", "Dato": "Date", "Kontakto": "Contact",
		"Notoj": "Notes", "Kopirajto": "Copyright"},
	"nl": {"Titel": "Title", "Vermelding": "Credit", "Auteur": "Author", "Auteurs": "Author", "Scenario": "Author",
		"Bron": "Source", "Versie": "Draft", "Versiedatum": "Draft date", "Datum": "Date",
		"Notities": "Notes", "Auteursrecht": "Copyright"},
	"de": {"Titel": "Title", "Nennung": "Credit", "Autor": "Author", "Autorin": "Author", "Autoren": "Author",
		"Drehbuch": "Author", "Quelle": "Source", "Vorlage": "Source", "Fassung": "Draft",
		"Datum der Fassung": "Draft date", "Fassungsdatum": "Draft date", "Datum": "Date", "Kontakt": "Contact",
		"Notizen": "Notes", "Anmerkungen": "Notes", "Urheberrecht": "Copyright"},
	"fr": {"Titre": "Title", "Crédit": "Credit", "Auteur": "Author", "Auteurs": "Author", "Scénario": "Author",
		"Version": "Draft", "Date de la version": "Draft date", "Date de version": "Draft date",
		"Coordonnées": "Contact", "Droits d'auteur": "Copyright"},
	"it": {"Titolo": "Title", "Credito": "Credit", "Autore": "Author", "Autori": "Author", "Sceneggiatura": "Author",
		"Fonte": "Source", "Soggetto": "Source", "Stesura": "Draft", "Data della stesura": "Draft date",
		"Data": "Date", "Contatti": "Contact", "Note": "Notes"},
	"ru": {"Название": "Title", "Титр": "Credit", "Автор": "Author", "Авторы": "Author", "Сценарий": "Author",
		"Источник": "Source", "По мотивам": "Source", "Вариант": "Draft", "Дата варианта": "Draft date",
		"Дата": "Date", "Контакты": "Contact", "Примечания": "Notes", "Авторское право": "Copyright"},
	"tok": {"nimi": "Title", "jan pali": "Author", "jan sitelen": "Author", "tan": "Source",
		"tenpo": "Date", "nasin toki": "Contact", "sona": "Notes"},
	"he": {"כותרת": "Title", "שם התסריט": "Title", "קרדיט": "Credit", "תסריט": "Author", "מחבר": "Author",
		"מחברת": "Author", "מקור": "Source", "טיוטה": "Draft", "תאריך טיוטה": "Draft date", "תאריך": "Date",
		"פרטי קשר": "Contact", "הערות": "Notes", "זכויות יוצרים": "Copyright"},
	"zh": {"片名": "Title", "标题": "Title", "標題": "Title", "署名": "Credit", "编剧": "Author", "編劇": "Author",
		"作者": "Author", "原著": "Source", "来源": "Source", "來源": "Source", "稿本": "Draft",
		"定稿日期": "Draft date", "日期": "Date", "联系方式": "Contact", "聯絡方式": "Contact",
		"备注": "Notes", "備註": "Notes", "版权": "Copyright", "版權": "Copyright"},
	"ko": {"제목": "Title", "크레딧": "Credit", "극본": "Author", "각본": "Author", "작가": "Author",
		"원작": "Source", "날짜": "Date", "연락처": "Contact", "메모": "Notes", "저작권": "Copyright"},
	"ja": {"題名": "Title", "タイトル": "Title", "クレジット": "Credit", "脚本": "Author", "作者": "Author",
		"原作": "Source", "稿": "Draft", "改訂日": "Draft date", "日付": "Date", "連絡先": "Contact",
		"備考": "Notes", "著作権": "Copyright"},
}

// DefaultLanguages are the default configuration's languages, each in
// full (a copy).
func DefaultLanguages() map[string]Language { return maps.Clone(defaultLanguages()) }

// formerlyBare are the default configuration's scene words that started
// a heading without their dot before 1.67.3 (ENE KUIREJO): ordinary words
// or a sentence's start, which now need it (docs/LANGUAGES.md, "A scene
// word of its own needs its dot").
var formerlyBare = []string{"ENE", "EKST", "EK", "INNEN", "AUSSEN", "ETABL", "BIN", "BUI", "BI", "BU", "OPEN",
	"INSA", "KON", "פנים", "חוץ"}

// Undotted is scenes with each of them that before 1.67.3 started a
// heading without its dot (ENE. of ENE) there without it too, as the
// reading before 1.19 (fountain.ParseLoose) reads them: an old script's
// "ENE KUIREJO" a heading there still. A word that always had its dot
// (EN., अंदर.) keeps it.
func Undotted(scenes []string) []string {
	out := slices.Clone(scenes)
	for _, w := range scenes {
		if bare, ok := strings.CutSuffix(w, "."); ok && slices.Contains(formerlyBare, strings.ToUpper(bare)) &&
			!slices.Contains(out, bare) {
			out = append(out, bare)
		}
	}
	return out
}
