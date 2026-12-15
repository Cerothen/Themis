package io.github.cerothen.themis.agent

import android.accessibilityservice.AccessibilityService
import android.view.accessibility.AccessibilityEvent

/**
 * Tracks the app in front and sends the child home from a blocked app on tiers below Device
 * Owner. As Device Owner it only tracks; suspension does the blocking.
 */
class BlockerAccessibilityService : AccessibilityService() {
    override fun onServiceConnected() { instance = this }

    override fun onAccessibilityEvent(event: AccessibilityEvent) {
        if (event.eventType != AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED) return
        val pkg = event.packageName?.toString() ?: return
        if (pkg == currentPackage) return
        currentPackage = pkg
        AgentService.poke(this)
    }

    override fun onInterrupt() {}

    override fun onDestroy() { instance = null; currentPackage = null; super.onDestroy() }

    companion object {
        @Volatile private var instance: BlockerAccessibilityService? = null
        @Volatile var currentPackage: String? = null
            private set

        fun goHome() { instance?.performGlobalAction(GLOBAL_ACTION_HOME) }
    }
}
