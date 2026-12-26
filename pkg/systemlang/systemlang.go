// Package systemlang tells the language the player's computer speaks.
package systemlang

import "strings"

// Code is the language part of the first language the system prefers, such as
// "ru" of ru-RU or ru_RU.UTF-8, in lower case. It is empty where the system
// names none.
func Code() string { return part(preferred()) }

func part(tag string) string {
	if i := strings.IndexAny(tag, "-_.@"); i >= 0 {
		tag = tag[:i]
	}
	return strings.ToLower(strings.TrimSpace(tag))
}
