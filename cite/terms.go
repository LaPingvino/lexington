// SPDX-License-Identifier: MIT OR GPL-3.0-or-later

package cite

// CSL's item types the readers give and the styles match on.
const (
	typeArticle         = "article"
	typeArticleJournal  = "article-journal"
	typeBook            = "book"
	typeChapter         = "chapter"
	typeManuscript      = "manuscript"
	typePaperConference = "paper-conference"
	typeReport          = "report"
	typeThesis          = "thesis"
	typeWebpage         = "webpage"
)

// CSL's variables; CSL-JSON's and BibTeX's fields of the same name hold
// them.
const (
	varAuthor         = "author"
	varCitationNumber = "citation-number"
	varEdition        = "edition"
	varEditor         = "editor"
	varIssued         = "issued"
	varLocator        = "locator"
	varNote           = "note"
	varNumber         = "number"
	varPage           = "page"
	varPublisher      = "publisher"
	varTitle          = "title"
	varVolume         = "volume"
	varYearSuffix     = "year-suffix"
)

// bibDate is BibLaTeX's date field.
const bibDate = "date"

// othersName is the name BibTeX's "and others" leaves at the end of a
// name list.
const othersName = "others"

// CSL's locator terms, as a locator's label reads.
const (
	locBook      = "book"
	locChapter   = "chapter"
	locFigure    = "figure"
	locLine      = "line"
	locNote      = "note"
	locNumber    = "number"
	locPage      = "page"
	locParagraph = "paragraph"
	locSection   = "section"
	locVerse     = "verse"
	locVolume    = "volume"
)

// CSL's element names and attribute values matched more than twice.
const (
	elemBibliography = "bibliography"
	attrTrue         = "true"
	formShort        = "short"
	valAll           = "all"
	valAlways        = "always"
	valFirst         = "first"
	valNever         = "never"
)
