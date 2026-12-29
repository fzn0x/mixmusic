package com.github.fzn0x.mixmusic.internal.phoneaccess

import android.graphics.Rect
import android.os.Bundle
import android.os.SystemClock
import android.view.InputDevice
import android.view.MotionEvent
import android.view.SurfaceView
import android.view.View
import android.view.ViewGroup
import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityManager
import android.view.accessibility.AccessibilityNodeInfo
import android.view.accessibility.AccessibilityNodeInfo.AccessibilityAction
import dev.mygo.*

// The implementation of package phoneaccess on Android, for TalkBack and the
// system's other accessibility services. MyGo draws the window in one view,
// whose accessibility node provider gives its elements as virtual ones; the
// events it sends of them pass the view's parent. All of it runs on the main
// thread (//mygo:mainthread).

fun makeReader(): Reader = ServiceReader()

private class ServiceReader : Reader {
    override fun follow(win: View, went: (Stop) -> Unit, turn: (Boolean) -> Unit) {
        val surface = surfaceOf(win)
        val parent = surface?.parent as? ViewGroup ?: throw NativeUnsupportedException()
        surface.setAccessibilityDelegate(Scrolls(turn))
        parent.setAccessibilityDelegate(Follows(surface, went))
    }

    override fun land(win: View, x: Double, y: Double) {
        val surface = surfaceOf(win) ?: return
        // Without a finger's exploring, as for Switch Access, no service goes
        // where one is, and MyGo would take it for a mouse.
        val services = surface.context.getSystemService(AccessibilityManager::class.java)
        if (services?.isTouchExplorationEnabled != true) return
        val density = surface.resources.displayMetrics.density
        // A finger that explores the screen there, for a moment: the services
        // know MyGo's elements alone, whose ids it keeps.
        surface.postDelayed({
            for (action in intArrayOf(MotionEvent.ACTION_HOVER_ENTER, MotionEvent.ACTION_HOVER_EXIT)) {
                val now = SystemClock.uptimeMillis()
                val event = MotionEvent.obtain(now, now, action, (x * density).toFloat(), (y * density).toFloat(), 0)
                event.source = InputDevice.SOURCE_TOUCHSCREEN
                surface.dispatchGenericMotionEvent(event)
                event.recycle()
            }
        }, GLIDE)
    }
}

/** In ms, how long the window glides there (readGlide in readalong.go), and MyGo may put off telling of what moved, 100, and a few frames. */
private const val GLIDE = 300L

/** In ms, how soon the reader goes to what a finger exploring the screen got to, at most. */
private const val FOLLOWS = 1000L

/** The view in v that MyGo draws in. */
private fun surfaceOf(v: View): View? {
    if (v is SurfaceView) return v
    if (v is ViewGroup) for (i in 0 until v.childCount) surfaceOf(v.getChildAt(i))?.let { return it }
    return null
}

/**
 * Offers the services to scroll the window on and back. The view isn't
 * TalkBack's idea of a list, which it would scroll as a swipe goes past the
 * last of all its elements, the tabs at the foot.
 */
private class Scrolls(private val turn: (Boolean) -> Unit) : View.AccessibilityDelegate() {
    override fun onInitializeAccessibilityNodeInfo(host: View, info: AccessibilityNodeInfo) {
        super.onInitializeAccessibilityNodeInfo(host, info)
        info.isScrollable = true
        info.addAction(AccessibilityAction.ACTION_SCROLL_FORWARD)
        info.addAction(AccessibilityAction.ACTION_SCROLL_BACKWARD)
    }

    override fun performAccessibilityAction(host: View, action: Int, args: Bundle?): Boolean {
        when (action) {
            AccessibilityNodeInfo.ACTION_SCROLL_FORWARD -> turn(false)
            AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD -> turn(true)
            else -> return super.performAccessibilityAction(host, action, args)
        }
        return true
    }
}

/** Tells went of the elements of surface that the screen reader goes to. */
private class Follows(private val surface: View, private val went: (Stop) -> Unit) : View.AccessibilityDelegate() {
    // While a finger explores the screen, what is under it stays there. As it
    // goes from one element to another, MyGo tells of the new one, and then at
    // once that the finger left the one before: another is set in between. Of an
    // element that went, as a line of the lyrics does, it never tells that. So
    // the reader going somewhere a while after the finger got to an element, at
    // entered, is a swipe. The reader may also get there only once the finger
    // left, and is where it was till then: reached is set once it did.
    private var exploring = false
    private var another = false
    private var reached = false
    private var entered = 0L

    override fun onRequestSendAccessibilityEvent(host: ViewGroup, child: View, event: AccessibilityEvent): Boolean {
        if (child === surface) when (event.eventType) {
            AccessibilityEvent.TYPE_VIEW_HOVER_ENTER -> {
                another = exploring
                exploring = true
                reached = false
                entered = SystemClock.uptimeMillis()
                surface.post { another = false }
            }
            AccessibilityEvent.TYPE_VIEW_HOVER_EXIT -> {
                if (!another) {
                    exploring = false
                    if (reached) tell()
                }
                another = false
            }
            AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUSED -> {
                reached = true
                if (!exploring || SystemClock.uptimeMillis() - entered > FOLLOWS) {
                    exploring = false
                    tell()
                }
            }
            // MyGo tells that the view changed, for which the services let go of
            // it alone: TalkBack went by where its elements were before, and
            // skipped those that came into view since.
            AccessibilityEvent.TYPE_WINDOW_CONTENT_CHANGED ->
                event.contentChangeTypes = event.contentChangeTypes or AccessibilityEvent.CONTENT_CHANGE_TYPE_SUBTREE
        }
        return super.onRequestSendAccessibilityEvent(host, child, event)
    }

    /** Tells of the element the reader is at, once it got there. */
    private fun tell() {
        surface.post {
            val info = surface.accessibilityNodeProvider?.findFocus(AccessibilityNodeInfo.FOCUS_ACCESSIBILITY) ?: return@post
            val box = Rect().also(info::getBoundsInScreen)
            val at = IntArray(2).also(surface::getLocationOnScreen)
            val d = surface.resources.displayMetrics.density.toDouble()
            went(Stop((box.left - at[0]) / d, (box.top - at[1]) / d, box.width() / d, box.height() / d,
                info.className == "android.view.View" && !info.isClickable, still = false, part = Box(0.0, 0.0, 0.0, 0.0)))
        }
    }
}
