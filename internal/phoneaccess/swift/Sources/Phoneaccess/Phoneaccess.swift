import ObjectiveC
import UIKit

// The implementation of package phoneaccess on iPhone and iPad, for VoiceOver
// (#1666). MyGo draws the window in one view, whose accessibilityElements are
// all that the window holds, in the order it is read, with what is past the
// edges of what scrolls. The view's class gets, through the Objective-C
// runtime, what MyGo leaves out of it, and only as long as it does. All of it
// runs on the main thread (//mygo:mainthread).

@MainActor func makeReader() throws -> any Reader { VoiceOver() }

@MainActor private final class VoiceOver: Reader {
    private var watch: NSObjectProtocol?
    /// Where VoiceOver, or a finger, asked what there is since VoiceOver last
    /// went to something, nil where it didn't.
    private var asked: CGPoint?
    /// What VoiceOver went to last, by MyGo's number of it, nil once three
    /// fingers turned the page, and where it was then.
    private var last: (node: Int?, point: CGPoint)?
    /// What land has VoiceOver go to, where the window stays as it is.
    private var landing: Int?
    /// The view that MyGo draws in.
    private weak var view: UIView?

    func follow(win: UIViewController, went: @escaping (Stop) -> Void, turn: @escaping (Bool) -> Void) throws {
        // By its name, as the view moves from page to page, and isn't always in
        // win's own.
        guard let drawn = NSClassFromString("MyGoHost.SurfaceWindow") as? UIView.Type else { throw NativeError.go("MyGo has no SurfaceWindow") }
        // Whether view shows win, and not another window, as an iPad's mini
        // player: win's own controller may lie under another page's.
        let shows: (UIView) -> Bool = { [weak win] view in
            var top = win
            while let around = top?.parent { top = around }
            return view.window != nil && view.window === top?.viewIfLoaded?.window
        }
        if #available(iOS 18.0, *) {
            let find: @convention(block) (UIView, CGPoint, UIEvent?) -> AnyObject? = { [weak self] view, point, _ in
                MainActor.assumeIsolated { self?.element(of: view, at: point) }
            }
            let hit = #selector(NSObject.accessibilityHitTest(_:event:))
            if Self.has(drawn, hit, beside: UIView.self) { hears(hit, of: drawn) } else { Self.add(hit, to: drawn, find) }
        }
        let scroll: @convention(block) (UIView, UIAccessibilityScrollDirection) -> Bool = { [weak self] view, way in
            MainActor.assumeIsolated {
                guard way == .up || way == .down, shows(view) else { return false }
                self?.last?.node = nil
                turn(way == .up)
                return true
            }
        }
        // MyGo's own is its elements'.
        let scrolled = #selector(NSObject.accessibilityScroll(_:))
        if !Self.has(NSClassFromString("MyGoHost.AccessElement"), scrolled, beside: UIAccessibilityElement.self) { Self.add(scrolled, to: drawn, scroll) }
        watch = NotificationCenter.default.addObserver(forName: UIAccessibility.elementFocusedNotification, object: nil, queue: nil) { [weak self] note in
            let element = note.userInfo?[UIAccessibility.focusedElementUserInfoKey] as? UIAccessibilityElement
            MainActor.assumeIsolated {
                guard let element, let view = element.accessibilityContainer as? UIView, shows(view) else { return }
                self?.reached(element, in: view, went)
            }
        }
    }

    /// Has VoiceOver stay at what it was at, or go to what three fingers brought
    /// there. As the window changes, MyGo makes every element again and has
    /// VoiceOver go to the page; it does nothing where MyGo keeps them.
    func land(win: UIViewController, x: Double, y: Double) throws {
        guard let view, let last else { return }
        let elements = Self.elements(of: view)
        if let on = UIAccessibility.focusedElement(using: .notificationVoiceOver) {
            // One of old, which UIKit may have taken from the view, and not something
            // of the system's that it went to since.
            guard let on = on as? UIAccessibilityElement, !elements.contains(where: { $0 === on }), on.accessibilityContainer.map({ $0 as? UIView === view }) ?? true else { return }
        }
        guard let to = last.node == nil ? element(of: view, at: last.point) : elements.first(where: { Self.number("node", of: $0) == last.node }) else { return }
        landing = Self.number("node", of: to)
        UIAccessibility.post(notification: .layoutChanged, argument: to)
    }

    /// Has MyGo's own hit test, which finds what a finger touches since its
    /// beta.20, note where it asked, as element(of:at:) does: the page stays where
    /// it is under a finger.
    private func hears(_ hit: Selector, of drawn: UIView.Type) {
        guard let own = class_getInstanceMethod(drawn, hit) else { return }
        typealias Find = @convention(c) (UIView, Selector, CGPoint, UIEvent?) -> AnyObject?
        let find = unsafeBitCast(method_getImplementation(own), to: Find.self)
        let told: @convention(block) (UIView, CGPoint, UIEvent?) -> AnyObject? = { [weak self] view, point, event in
            let found = find(view, hit, point, event)
            // Last, as it may ask one of the views inside of this one first.
            MainActor.assumeIsolated { self?.asked = point }
            return found
        }
        method_setImplementation(own, imp_implementationWithBlock(told))
    }

    /// The element on top at point. VoiceOver took the first one there: the
    /// page, which holds all the rest.
    private func element(of view: UIView, at point: CGPoint) -> UIAccessibilityElement? {
        let elements = Self.elements(of: view)
        asked = point
        // What is inside of another comes after it, and the bars after the page.
        for i in elements.indices.reversed() where elements[i].accessibilityFrameInContainerSpace.contains(point) {
            guard Self.scrolls(i, of: elements) else { return elements[i] }
            // Past the part of the window that shows it, it lies behind a bar.
            let part = Self.part(of: i, in: elements)
            if let part, !elements[part].accessibilityFrameInContainerSpace.contains(point) { continue }
            // A control that stays lies over it, as the sidebar's and a sheet's
            // Close, though it comes first.
            let over = elements[(part ?? -1) + 1 ..< i].indices.last {
                !elements[$0].accessibilityTraits.isEmpty && elements[$0].accessibilityFrameInContainerSpace.contains(point) && !Self.scrolls($0, of: elements)
            }
            return elements[over ?? i]
        }
        return nil
    }

    /// Tells went of element, which VoiceOver went to, once it rests there, and
    /// where MyGo has it come into view itself, once it did.
    private func reached(_ element: UIAccessibilityElement, in view: UIView, _ went: @escaping (Stop) -> Void) {
        guard let node = Self.number("node", of: element) else { return }
        let box = element.accessibilityFrameInContainerSpace
        // Where a finger is, or what came where VoiceOver was.
        let found = asked.flatMap { box.contains($0) ? $0 : nil }
        self.view = view
        last = (node, found ?? CGPoint(x: box.midX, y: box.midY))
        let still = found != nil || node == landing
        (asked, landing) = (nil, nil)
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
            MainActor.assumeIsolated {
                let elements = Self.elements(of: view)
                guard self?.last?.node == node, let i = elements.firstIndex(where: { Self.number("node", of: $0) == node }) else { return }
                let box = elements[i].accessibilityFrameInContainerSpace
                let part = Self.part(of: i, in: elements).map { elements[$0].accessibilityFrameInContainerSpace } ?? .zero
                went(Stop(x: box.minX, y: box.minY, w: box.width, h: box.height, holds: Self.holds(elements[i]), still: still || !Self.scrolls(i, of: elements),
                          part: Box(x: part.minX, y: part.minY, w: part.width, h: part.height)))
            }
        }
    }

    private static func elements(of view: UIView) -> [UIAccessibilityElement] {
        view.accessibilityElements as? [UIAccessibilityElement] ?? []
    }

    /// Whether element only holds others, as a list or the page.
    private static func holds(_ element: UIAccessibilityElement) -> Bool {
        element.accessibilityTraits.isEmpty && (number("actions", of: element) ?? 0) & 1 == 0
    }

    /// The part of the window that shows the element at i, which scrolls in it, as
    /// the page: the last one before it that holds others and stays itself.
    private static func part(of i: Int, in elements: [UIAccessibilityElement]) -> Int? {
        elements[..<i].indices.last { holds(elements[$0]) && !scrolls($0, of: elements) }
    }

    /// Whether something scrolls the element at i, as the page does all in it:
    /// MyGo's platform.ActionScrollIntoView. MyGo doesn't tell it of one that is
    /// off, which scrolls with those around it, and tells it of every link in a
    /// text, for which the text tells: its node has the text's as its lower half.
    private static func scrolls(_ i: Int, of elements: [UIAccessibilityElement]) -> Bool {
        func scrolls(_ element: UIAccessibilityElement?) -> Bool {
            guard let element, let node = number("node", of: element) else { return false }
            let text = node >> 61 == 1 ? elements.first { number("node", of: $0) == node & 0xffff_ffff } : nil
            return (number("actions", of: text ?? element) ?? 0) & 1 << 5 != 0
        }
        func on(_ element: UIAccessibilityElement) -> Bool { !element.accessibilityTraits.contains(.notEnabled) }
        return scrolls(elements[i]) || !on(elements[i]) && scrolls(elements[..<i].last(where: on)) && scrolls(elements[(i + 1)...].first(where: on))
    }

    /// The number that MyGo keeps as name in element, nil where it has none.
    private static func number(_ name: String, of element: UIAccessibilityElement) -> Int? {
        guard let kept = class_getInstanceVariable(type(of: element), name) else { return nil }
        return Unmanaged.passUnretained(element).toOpaque().load(fromByteOffset: ivar_getOffset(kept), as: Int.self)
    }

    /// Adds method to the class of MyGo's view, unless MyGo gives it one.
    private static func add(_ method: Selector, to drawn: UIView.Type, _ block: Any) {
        guard let plain = class_getInstanceMethod(UIView.self, method), !has(drawn, method, beside: UIView.self) else { return }
        class_addMethod(drawn, method, imp_implementationWithBlock(block), method_getTypeEncoding(plain))
    }

    /// Whether what, a class of MyGo's, has a method of its own beside UIKit's.
    private static func has(_ what: AnyClass?, _ method: Selector, beside plain: AnyClass) -> Bool {
        what.map { class_getInstanceMethod($0, method) != class_getInstanceMethod(plain, method) } ?? false
    }
}
