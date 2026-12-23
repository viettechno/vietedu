// Package bankfeed owns incoming bank transactions, whatever their source: manual entry, statement or API.
//
// Other modules may import this package only, never its subpackages, and never
// query the bankfeed schema themselves.
package bankfeed
