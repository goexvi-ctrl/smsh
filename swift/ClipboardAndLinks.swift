// What pbcopy, pbpaste and open need from an app for iOS: the clipboard, and the
// way to other apps. This file needs no other and can be copied into an app.
#if os(iOS)
import UIKit

/// The clipboard, for pbcopy and pbpaste. Call it from any thread but the main
/// one, for which it waits.
public enum ShellClipboard {
    public struct Problem: LocalizedError {
        public let message: String
        public var errorDescription: String? { message }
    }

    public static func copy(_ text: String) throws {
        try checkOnScreen()
        UIPasteboard.general.string = text
    }

    /// The text on the clipboard, or "" if there is none. iOS may ask the user
    /// whether the app can have it, and the text may have to come from another
    /// device: this waits for both.
    public static func paste() throws -> String {
        try checkOnScreen()
        // This is known without asking anybody.
        guard UIPasteboard.general.hasStrings else { return "" }
        guard let text = UIPasteboard.general.string else {
            throw Problem(message: "the paste was not allowed")
        }
        return text
    }

    /// In the background an app finds the clipboard empty, which would look like
    /// an answer.
    private static func checkOnScreen() throws {
        let away = DispatchQueue.main.sync {
            UIApplication.shared.applicationState == .background
        }
        if away {
            throw Problem(message: "the app is not on the screen, and has no access to the clipboard")
        }
    }
}

/// Links, for open.
public enum ShellLink {
    /// Hands `link` to iOS, which opens it in the app for it. `done` gets what
    /// went wrong, or nil.
    @MainActor
    public static func open(_ link: String, done: @escaping @MainActor (String?) -> Void) {
        guard let url = URL(string: link), url.scheme != nil else {
            return done("not a link")
        }
        // iOS opens another app only for one that is on the screen.
        guard UIApplication.shared.applicationState != .background else {
            return done("the app is not on the screen, and cannot open a link")
        }
        UIApplication.shared.open(url) { opened in
            MainActor.assumeIsolated {
                done(opened ? nil : "there is no app for this link")
            }
        }
    }
}
#endif
