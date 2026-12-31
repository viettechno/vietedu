// Package subscription owns the plans that organizations use: how many students
// they may have, until when, and with which features.
//
// Other modules may import this package only, never its subpackages, and never
// query the subscription schema themselves. The module knows nothing about the
// others' data: they tell it what they are about to do.
package subscription
