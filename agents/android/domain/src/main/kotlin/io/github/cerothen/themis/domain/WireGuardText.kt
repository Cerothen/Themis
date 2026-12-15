package io.github.cerothen.themis.domain

/** Edits to a wg-quick configuration before the tablet brings it up. */
object WireGuardText {
    /**
     * Keeps [pkg] out of the tunnel: adds it to the [Interface] section's ExcludedApplications.
     * A configuration that lists IncludedApplications already leaves every other app out.
     */
    fun excludeApp(text: String, pkg: String): String {
        val lines = text.replace("\r\n", "\n").lines().toMutableList()
        val start = lines.indexOfFirst { it.trim().equals("[Interface]", ignoreCase = true) }
        if (start < 0) return text
        var end = (start + 1 until lines.size).firstOrNull { lines[it].trim().startsWith("[") } ?: lines.size
        fun key(line: String) = line.substringBefore('=').trim().lowercase()
        val section = start + 1 until end
        if (section.any { key(lines[it]) == "includedapplications" }) return lines.joinToString("\n")
        val ex = section.firstOrNull { key(lines[it]) == "excludedapplications" }
        if (ex == null) {
            lines.add(start + 1, "ExcludedApplications = $pkg")
            end++
        } else {
            val apps = lines[ex].substringAfter('=').split(',').map { it.trim() }.filter { it.isNotEmpty() }
            if (pkg !in apps) lines[ex] = "ExcludedApplications = " + (apps + pkg).joinToString(", ")
        }
        return lines.joinToString("\n")
    }
}
