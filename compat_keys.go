package textual

// Compatibility facade for package keys.
//
// Code in this file re-exports the public API that used to live in the root
// textual package so existing callers keep compiling.

import (
	txkeys "github.com/chhongzh/go-textualize/keys"
)

// ASCIIKeyNames maps ASCII control characters to key names.
var ASCIIKeyNames = txkeys.ASCIIKeyNames

// CharacterToKey converts a single character to a key value.
//
// This transformation can be undone by GetUnicodeNameFromKey. It is the Go
// equivalent of textual.keys._character_to_key.
var CharacterToKey = txkeys.CharacterToKey

// FormatKey returns the value that should be displayed in the app when
// referring to the given key (e.g. in the Footer widget).
//
// Given a key (i.e. the `key` string argument to Binding), FormatKey returns
// the value that should be displayed in the app when referring to this key.
var FormatKey = txkeys.FormatKey

// GetKeyAliases returns all aliases for the given key, including the key itself.
//
// This is the Go equivalent of textual.keys._get_key_aliases.
var GetKeyAliases = txkeys.GetKeyAliases

// GetUnicodeNameFromKey returns the best guess for the Unicode name of the
// character corresponding to the key.
//
// This is the Go equivalent of textual.keys._get_unicode_name_from_key.
var GetUnicodeNameFromKey = txkeys.GetUnicodeNameFromKey

// KeyAliases maps keys to alternative names that should trigger the same binding.
var KeyAliases = txkeys.KeyAliases

// KeyDisplayAliases maps keys to the string shown for them in the UI.
var KeyDisplayAliases = txkeys.KeyDisplayAliases

// MARK: keys-maps
// KeyNameReplacements maps obscure Unicode name fragments to common terms.
var KeyNameReplacements = txkeys.KeyNameReplacements

// KeyToCharacter returns the character associated with a key identifier.
//
// The second return value is false when no character could be found (Python
// returns None in that case).
var KeyToCharacter = txkeys.KeyToCharacter

// KeyToUnicodeName maps friendly key names back to their Unicode character names.
var KeyToUnicodeName = txkeys.KeyToUnicodeName

// Keys is the list of keys for use in key bindings.
//
// In Python this is a str Enum, so every value compares equal to its string
// value. In Go, Keys is a string type: compare it directly against a string
// literal or use k.String().
//
// The Go constant names are the Python member names prefixed with "Keys"
// (Keys.Escape becomes KeysEscape) so they cannot clash with other
// package-level identifiers such as the Right container widget or Enter event.
type Keys = txkeys.Keys

// MARK: keys-constants.
const KeysAny = txkeys.KeysAny

// MARK: keys-constants.
const KeysBackTab = txkeys.KeysBackTab

// MARK: keys-constants.
const KeysBackspace = txkeys.KeysBackspace

// MARK: keys-constants.
const KeysControl0 = txkeys.KeysControl0

// MARK: keys-constants.
const KeysControl1 = txkeys.KeysControl1

// MARK: keys-constants.
const KeysControl2 = txkeys.KeysControl2

// MARK: keys-constants.
const KeysControl3 = txkeys.KeysControl3

// MARK: keys-constants.
const KeysControl4 = txkeys.KeysControl4

// MARK: keys-constants.
const KeysControl5 = txkeys.KeysControl5

// MARK: keys-constants.
const KeysControl6 = txkeys.KeysControl6

// MARK: keys-constants.
const KeysControl7 = txkeys.KeysControl7

// MARK: keys-constants.
const KeysControl8 = txkeys.KeysControl8

// MARK: keys-constants.
const KeysControl9 = txkeys.KeysControl9

// MARK: keys-constants.
const KeysControlA = txkeys.KeysControlA

// MARK: keys-constants.
const KeysControlAt = txkeys.KeysControlAt

// MARK: keys-constants.
const KeysControlB = txkeys.KeysControlB

// MARK: keys-constants.
const KeysControlBackslash = txkeys.KeysControlBackslash

// MARK: keys-constants.
const KeysControlC = txkeys.KeysControlC

// MARK: keys-constants.
const KeysControlCircumflex = txkeys.KeysControlCircumflex

// MARK: keys-constants.
const KeysControlD = txkeys.KeysControlD

// MARK: keys-constants.
const KeysControlDelete = txkeys.KeysControlDelete

// MARK: keys-constants.
const KeysControlDown = txkeys.KeysControlDown

// MARK: keys-constants.
const KeysControlE = txkeys.KeysControlE

// MARK: keys-constants.
const KeysControlEnd = txkeys.KeysControlEnd

// MARK: keys-constants.
const KeysControlF = txkeys.KeysControlF

// MARK: keys-constants.
const KeysControlF1 = txkeys.KeysControlF1

// MARK: keys-constants.
const KeysControlF10 = txkeys.KeysControlF10

// MARK: keys-constants.
const KeysControlF11 = txkeys.KeysControlF11

// MARK: keys-constants.
const KeysControlF12 = txkeys.KeysControlF12

// MARK: keys-constants.
const KeysControlF13 = txkeys.KeysControlF13

// MARK: keys-constants.
const KeysControlF14 = txkeys.KeysControlF14

// MARK: keys-constants.
const KeysControlF15 = txkeys.KeysControlF15

// MARK: keys-constants.
const KeysControlF16 = txkeys.KeysControlF16

// MARK: keys-constants.
const KeysControlF17 = txkeys.KeysControlF17

// MARK: keys-constants.
const KeysControlF18 = txkeys.KeysControlF18

// MARK: keys-constants.
const KeysControlF19 = txkeys.KeysControlF19

// MARK: keys-constants.
const KeysControlF2 = txkeys.KeysControlF2

// MARK: keys-constants.
const KeysControlF20 = txkeys.KeysControlF20

// MARK: keys-constants.
const KeysControlF21 = txkeys.KeysControlF21

// MARK: keys-constants.
const KeysControlF22 = txkeys.KeysControlF22

// MARK: keys-constants.
const KeysControlF23 = txkeys.KeysControlF23

// MARK: keys-constants.
const KeysControlF24 = txkeys.KeysControlF24

// MARK: keys-constants.
const KeysControlF3 = txkeys.KeysControlF3

// MARK: keys-constants.
const KeysControlF4 = txkeys.KeysControlF4

// MARK: keys-constants.
const KeysControlF5 = txkeys.KeysControlF5

// MARK: keys-constants.
const KeysControlF6 = txkeys.KeysControlF6

// MARK: keys-constants.
const KeysControlF7 = txkeys.KeysControlF7

// MARK: keys-constants.
const KeysControlF8 = txkeys.KeysControlF8

// MARK: keys-constants.
const KeysControlF9 = txkeys.KeysControlF9

// MARK: keys-constants.
const KeysControlG = txkeys.KeysControlG

// MARK: keys-constants.
const KeysControlH = txkeys.KeysControlH

// MARK: keys-constants.
const KeysControlHome = txkeys.KeysControlHome

// MARK: keys-constants.
const KeysControlI = txkeys.KeysControlI

// MARK: keys-constants.
const KeysControlInsert = txkeys.KeysControlInsert

// MARK: keys-constants.
const KeysControlJ = txkeys.KeysControlJ

// MARK: keys-constants.
const KeysControlK = txkeys.KeysControlK

// MARK: keys-constants.
const KeysControlL = txkeys.KeysControlL

// MARK: keys-constants.
const KeysControlLeft = txkeys.KeysControlLeft

// MARK: keys-constants.
const KeysControlM = txkeys.KeysControlM

// MARK: keys-constants.
const KeysControlN = txkeys.KeysControlN

// MARK: keys-constants.
const KeysControlO = txkeys.KeysControlO

// MARK: keys-constants.
const KeysControlP = txkeys.KeysControlP

// MARK: keys-constants.
const KeysControlPageDown = txkeys.KeysControlPageDown

// MARK: keys-constants.
const KeysControlPageUp = txkeys.KeysControlPageUp

// MARK: keys-constants.
const KeysControlQ = txkeys.KeysControlQ

// MARK: keys-constants.
const KeysControlR = txkeys.KeysControlR

// MARK: keys-constants.
const KeysControlRight = txkeys.KeysControlRight

// MARK: keys-constants.
const KeysControlS = txkeys.KeysControlS

// MARK: keys-constants.
const KeysControlShift0 = txkeys.KeysControlShift0

// MARK: keys-constants.
const KeysControlShift1 = txkeys.KeysControlShift1

// MARK: keys-constants.
const KeysControlShift2 = txkeys.KeysControlShift2

// MARK: keys-constants.
const KeysControlShift3 = txkeys.KeysControlShift3

// MARK: keys-constants.
const KeysControlShift4 = txkeys.KeysControlShift4

// MARK: keys-constants.
const KeysControlShift5 = txkeys.KeysControlShift5

// MARK: keys-constants.
const KeysControlShift6 = txkeys.KeysControlShift6

// MARK: keys-constants.
const KeysControlShift7 = txkeys.KeysControlShift7

// MARK: keys-constants.
const KeysControlShift8 = txkeys.KeysControlShift8

// MARK: keys-constants.
const KeysControlShift9 = txkeys.KeysControlShift9

// MARK: keys-constants.
const KeysControlShiftDelete = txkeys.KeysControlShiftDelete

// MARK: keys-constants.
const KeysControlShiftDown = txkeys.KeysControlShiftDown

// MARK: keys-constants.
const KeysControlShiftEnd = txkeys.KeysControlShiftEnd

// MARK: keys-constants.
const KeysControlShiftHome = txkeys.KeysControlShiftHome

// MARK: keys-constants.
const KeysControlShiftInsert = txkeys.KeysControlShiftInsert

// MARK: keys-constants.
const KeysControlShiftLeft = txkeys.KeysControlShiftLeft

// MARK: keys-constants.
const KeysControlShiftPageDown = txkeys.KeysControlShiftPageDown

// MARK: keys-constants.
const KeysControlShiftPageUp = txkeys.KeysControlShiftPageUp

// MARK: keys-constants.
const KeysControlShiftRight = txkeys.KeysControlShiftRight

// MARK: keys-constants.
const KeysControlShiftUp = txkeys.KeysControlShiftUp

// MARK: keys-constants.
const KeysControlSpace = txkeys.KeysControlSpace

// MARK: keys-constants.
const KeysControlSquareClose = txkeys.KeysControlSquareClose

// MARK: keys-constants.
const KeysControlT = txkeys.KeysControlT

// MARK: keys-constants.
const KeysControlU = txkeys.KeysControlU

// MARK: keys-constants.
const KeysControlUnderscore = txkeys.KeysControlUnderscore

// MARK: keys-constants.
const KeysControlUp = txkeys.KeysControlUp

// MARK: keys-constants.
const KeysControlV = txkeys.KeysControlV

// MARK: keys-constants.
const KeysControlW = txkeys.KeysControlW

// MARK: keys-constants.
const KeysControlX = txkeys.KeysControlX

// MARK: keys-constants.
const KeysControlY = txkeys.KeysControlY

// MARK: keys-constants.
const KeysControlZ = txkeys.KeysControlZ

// MARK: keys-constants.
const KeysDelete = txkeys.KeysDelete

// MARK: keys-constants.
const KeysDown = txkeys.KeysDown

// MARK: keys-constants.
const KeysEnd = txkeys.KeysEnd

// MARK: keys-constants.
const KeysEnter = txkeys.KeysEnter

// MARK: keys-constants.
const KeysEscape = txkeys.KeysEscape

// MARK: keys-constants.
const KeysF1 = txkeys.KeysF1

// MARK: keys-constants.
const KeysF10 = txkeys.KeysF10

// MARK: keys-constants.
const KeysF11 = txkeys.KeysF11

// MARK: keys-constants.
const KeysF12 = txkeys.KeysF12

// MARK: keys-constants.
const KeysF13 = txkeys.KeysF13

// MARK: keys-constants.
const KeysF14 = txkeys.KeysF14

// MARK: keys-constants.
const KeysF15 = txkeys.KeysF15

// MARK: keys-constants.
const KeysF16 = txkeys.KeysF16

// MARK: keys-constants.
const KeysF17 = txkeys.KeysF17

// MARK: keys-constants.
const KeysF18 = txkeys.KeysF18

// MARK: keys-constants.
const KeysF19 = txkeys.KeysF19

// MARK: keys-constants.
const KeysF2 = txkeys.KeysF2

// MARK: keys-constants.
const KeysF20 = txkeys.KeysF20

// MARK: keys-constants.
const KeysF21 = txkeys.KeysF21

// MARK: keys-constants.
const KeysF22 = txkeys.KeysF22

// MARK: keys-constants.
const KeysF23 = txkeys.KeysF23

// MARK: keys-constants.
const KeysF24 = txkeys.KeysF24

// MARK: keys-constants.
const KeysF3 = txkeys.KeysF3

// MARK: keys-constants.
const KeysF4 = txkeys.KeysF4

// MARK: keys-constants.
const KeysF5 = txkeys.KeysF5

// MARK: keys-constants.
const KeysF6 = txkeys.KeysF6

// MARK: keys-constants.
const KeysF7 = txkeys.KeysF7

// MARK: keys-constants.
const KeysF8 = txkeys.KeysF8

// MARK: keys-constants.
const KeysF9 = txkeys.KeysF9

// MARK: keys-constants.
const KeysHome = txkeys.KeysHome

// MARK: keys-constants.
const KeysIgnore = txkeys.KeysIgnore

// MARK: keys-constants.
const KeysInsert = txkeys.KeysInsert

// MARK: keys-constants.
const KeysLeft = txkeys.KeysLeft

// MARK: keys-constants.
const KeysPageDown = txkeys.KeysPageDown

// MARK: keys-constants.
const KeysPageUp = txkeys.KeysPageUp

// MARK: keys-constants.
const KeysReturn = txkeys.KeysReturn

// MARK: keys-constants.
const KeysRight = txkeys.KeysRight

// MARK: keys-constants.
const KeysScrollDown = txkeys.KeysScrollDown

// MARK: keys-constants.
const KeysScrollUp = txkeys.KeysScrollUp

// MARK: keys-constants.
const KeysShiftControlEnd = txkeys.KeysShiftControlEnd

// MARK: keys-constants.
const KeysShiftControlHome = txkeys.KeysShiftControlHome

// MARK: keys-constants.
const KeysShiftControlLeft = txkeys.KeysShiftControlLeft

// MARK: keys-constants.
const KeysShiftControlRight = txkeys.KeysShiftControlRight

// MARK: keys-constants.
const KeysShiftDelete = txkeys.KeysShiftDelete

// MARK: keys-constants.
const KeysShiftDown = txkeys.KeysShiftDown

// MARK: keys-constants.
const KeysShiftEnd = txkeys.KeysShiftEnd

// MARK: keys-constants.
const KeysShiftEscape = txkeys.KeysShiftEscape

// MARK: keys-constants.
const KeysShiftHome = txkeys.KeysShiftHome

// MARK: keys-constants.
const KeysShiftInsert = txkeys.KeysShiftInsert

// MARK: keys-constants.
const KeysShiftLeft = txkeys.KeysShiftLeft

// MARK: keys-constants.
const KeysShiftPageDown = txkeys.KeysShiftPageDown

// MARK: keys-constants.
const KeysShiftPageUp = txkeys.KeysShiftPageUp

// MARK: keys-constants.
const KeysShiftRight = txkeys.KeysShiftRight

// MARK: keys-constants.
const KeysShiftUp = txkeys.KeysShiftUp

// MARK: keys-constants.
const KeysSpace = txkeys.KeysSpace

// MARK: keys-constants.
const KeysTab = txkeys.KeysTab

// MARK: keys-constants.
const KeysUp = txkeys.KeysUp

// NormalizeKeyList normalizes a comma separated list of keys, replacing
// single letter keys with their full name.
//
// This is the Go equivalent of textual.keys._normalize_key_list.
var NormalizeKeyList = txkeys.NormalizeKeyList

// ReplacedKeys is the inverse of KeyNameReplacements.
var ReplacedKeys = txkeys.ReplacedKeys
