package io.github.cerothen.themis.agent

import java.io.File

/**
 * Keeps a slip in the terminal from cutting this device off: commands that remove, reset or stop
 * an app the server needs, or turn Wi-Fi off, say so instead of running. It works on the finished
 * arguments, so history, scripts and xargs are covered. It is no lock: whoever writes
 * /system/bin/pm in full gets it.
 */
internal object ShellGuard {
    private const val DIR = "/data/local/tmp/.terminal"
    private val TOOLS = listOf("pm", "am", "cmd", "svc", "rm")

    /** A script that takes the tool and its arguments. [needed] are package names. ASCII without single quotes. */
    fun script(needed: List<String>, bin: String = "/system/bin"): String {
        val names = needed.filter { it.matches(Regex("[A-Za-z0-9_.]+")) }.joinToString("|") { "$it|$it/*" }
        val files = names.split('|').joinToString("|") { "$it|*/$it" }
        return """
            tool=${'$'}1; shift
            run() { exec $bin/"${'$'}tool" "${'$'}@"; }
            no() { echo "Not run: ${'$'}1" >&2; exit 1; }
            wifi() { no "without Wi-Fi this terminal and the server lose the device."; }
            app() {
              case "${'$'}1" in clear|uninstall|disable|disable-user|disable-until-used|hide|suspend|force-stop) ;; *) return ;; esac
              for a in "${'$'}@"; do case "${'$'}a" in $names) no "the server needs ${'$'}a to manage this device. To let the device go, use Stop managing in the web app." ;; esac; done
            }
            case "${'$'}tool" in
              rm)
                for a in "${'$'}@"; do case "${'$'}{a%/}" in
                  $files|""|/data|/data/app|/data/data|/data/user|/data/user/0|/data/user_de|/data/user_de/0|/data/system|/data/system/device_*)
                    [ -n "${'$'}a" ] && no "${'$'}a holds what the server needs to manage this device." ;;
                esac; done ;;
              pm|am) app "${'$'}@" ;;
              svc) [ "${'$'}1 ${'$'}2" = "wifi disable" ] && wifi ;;
              cmd)
                at=1; [ "${'$'}1" = -w ] && at=3
                i=0; service=; verb=; state=
                for a in "${'$'}@"; do i=${'$'}((i+1)); case ${'$'}((i-at)) in 0) service=${'$'}a ;; 1) verb=${'$'}a ;; 2) state=${'$'}a ;; esac; done
                case "${'$'}service ${'$'}verb ${'$'}state" in
                  "wifi set-wifi-enabled disabled") wifi ;;
                  "package "*|"activity "*) app "${'$'}verb" "${'$'}@" ;;
                esac ;;
            esac
            run "${'$'}@"
        """.trimIndent() + "\n"
    }

    /** Sends a signal to the shell [pid] and all that runs in it. The shell comes first, or it would go on with the rest of the line. */
    fun signal(pid: Int, name: String) =
        "k() { ps -A -o PID,PPID | while read -r p q; do [ \"\$q\" = \"\$1\" ] && { echo \$p; k \$p; }; done; }; kill -$name $pid \$(k $pid)"

    /** For adb's shell: puts the guard first in PATH, for everything started from there. */
    fun commands(needed: List<String>, root: Boolean = false): String =
        "d=$DIR${if (root) "-root" else ""}; mkdir -p \$d; printf %s '${script(needed)}' >\$d/guard; " +
            "for t in ${TOOLS.joinToString(" ")}; do printf '#!/system/bin/sh\\nexec /system/bin/sh %s/guard %s \"\$@\"\\n' \$d \$t >\$d/\$t; done; " +
            "chmod 755 \$d/*; export PATH=\$d:\$PATH; "

    /** For this app's own shell: Android lets an app start no programs from its own folders, so these are functions. */
    fun functions(file: File, needed: List<String>): String {
        file.writeText(script(needed))
        return TOOLS.joinToString("") { "$it() { /system/bin/sh '${file.path}' $it \"\$@\"; }\n" }
    }
}
