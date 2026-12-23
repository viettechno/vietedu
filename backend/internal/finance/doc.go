// Package finance owns tuition and payments, which share one schema so that confirming money is one transaction.
//
// Other modules may import this package only, never its subpackages, and never
// query the finance schema themselves.
package finance
