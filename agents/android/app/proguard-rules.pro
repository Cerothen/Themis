# The app's log (DebugLog) shows names and lines as they are in the source.
-dontobfuscate
-keepattributes SourceFile,LineNumberTable

# kotlinx.serialization keeps its generated serializers through its own consumer rules.
# Components named in the manifest are kept by AAPT.

# Wireless ADB: SPAKE2 and Conscrypt are JNI libraries whose native code looks up Java classes,
# fields and methods by name, and libadb-android ships no consumer rules.
-keep class io.github.muntashirakon.** { *; }
-keep class org.conscrypt.** { *; }
-dontwarn org.conscrypt.**
-dontwarn org.bouncycastle.**
-dontwarn io.github.muntashirakon.**
