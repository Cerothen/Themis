package io.github.cerothen.themis.domain

/**
 * Whether Wi-Fi has to stay on, and Bluetooth on (true), off (false) or as people like it (null).
 * The Windows agent has the same in `rules/radios.go`.
 */
data class Radios(val wifiOn: Boolean = false, val bluetooth: Boolean? = null) {
    /** Airplane mode would turn off what has to stay on. */
    val noAirplane: Boolean get() = wifiOn || bluetooth == true

    companion object {
        val FREE = Radios()

        /** A hardware group that blocks Bluetooth wins over keeping it on. */
        fun of(rules: ChildRules) = Radios(
            rules.flag("wifi.keep_on"),
            when (rules.text("hardware.bluetooth_power")) {
                "off" -> false
                "on" -> if (rules.hardwareBlocked("bluetooth")) false else true
                else -> null
            },
        )
    }
}
