import Foundation

// The implementation of package phonefiles on iPhone and iPad (#905).

func makeBackup() throws -> any Backup { CloudBackup() }

// An iPhone or an iPad has no SD card: the downloads stay in the app's own
// storage (#1440).
func makeStorage() throws -> any Storage { throw NativeError.unsupported }

// CloudBackup is iCloud's backup of the app's files, which leaves out what
// a file's URL marks as excluded from it: a folder's mark leaves out all
// the folder holds.
final class CloudBackup: Backup, @unchecked Sendable {
    func exclude(path: String) throws {
        var url = URL(fileURLWithPath: path)
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try url.setResourceValues(values)
    }
}
