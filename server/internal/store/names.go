package store

import "regexp"

// An email address, from the last character before its @.
var emailTail = regexp.MustCompile(`(\S)(?:@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)+)+`)

// PublicName is a username as other players see it. Some people sign up with an
// email address: others see only the part before the @. It works inside longer
// text too, as in the name of a tournament called after its host.
func PublicName(name string) string { return emailTail.ReplaceAllString(name, "$1") }
