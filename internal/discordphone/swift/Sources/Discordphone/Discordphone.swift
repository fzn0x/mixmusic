import Foundation

// The implementation of package discordphone on iPhones and iPads (#1151),
// over Discord's Social SDK, which comes next: until then, both factories
// say they can't, and Go shows no Discord rows.

func makePresence() throws -> any Presence { throw NativeError.unsupported }

func makeAccount() throws -> any Account { throw NativeError.unsupported }
