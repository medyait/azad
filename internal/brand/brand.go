// Azad — MedyaIT · designed by Saeed

// Package brand holds Azad's visual identity: name, slogans and logo.
package brand

import _ "embed"

const Name = "Azad"

// The maker. The author is credited by first name only: "Saeed" in English text, "سعید" in Persian text.
const (
	Company  = "MedyaIT"
	Website  = "www.medyait.com"
	Author   = "Saeed"
	AuthorFA = "سعید"
)

// Slogans in Persian, Central Kurdish (Sorani) and English.
const (
	SloganFA  = "اینترنت حق همگان است"
	SloganCKB = "ئینتەرنێت، مافی هەمووانە"
	SloganEN  = "Internet is everyone's right"
)

// LogoSVG is the Azad mark (blue→teal rounded square with an "A" whose crossbar is a wing).
//
//go:embed logo.svg
var LogoSVG []byte
