import java.time.ZoneOffset
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

// Version from the build time in UTC (docs/spec/versioning.md). CI passes -PthemisBuildTime
// (ISO-8601) so every build of one commit gets the same version.
val buildTime: ZonedDateTime = providers.gradleProperty("themisBuildTime").orNull
    ?.let { ZonedDateTime.parse(it).withZoneSameInstant(ZoneOffset.UTC) }
    ?: ZonedDateTime.now(ZoneOffset.UTC).withSecond(0).withNano(0)

android {
    namespace = "io.github.cerothen.themis.agent"
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }

    defaultConfig {
        // Changing the application ID or signing key later means releasing Device Owner first.
        applicationId = providers.gradleProperty("themisApplicationId").getOrElse("io.github.cerothen.themis")
        minSdk = 26
        targetSdk = 36
        versionName = "d" + buildTime.format(DateTimeFormatter.ofPattern("yy.MM.ddHHmm"))
        versionCode = buildTime.format(DateTimeFormatter.ofPattern("yyDDDHHmm")).toInt()
        // The oldest server this app can talk to (docs/spec/versioning.md); the server checks the other way round.
        buildConfigField("String", "MIN_SERVER", "\"s26.12.210000\"")
        resValue("string", "app_name", providers.gradleProperty("themisAppName").getOrElse("Themis"))
    }

    signingConfigs {
        // A fixed debug key in the repo, so every CI and local debug build can update the last one.
        // Android refuses updates signed with a different key; the default per-machine key changed every CI run.
        getByName("debug") {
            storeFile = file("debug.keystore")
            storePassword = "android"
            keyAlias = "androiddebugkey"
            keyPassword = "android"
        }
        // Release key from the environment (CI secrets); without it release builds use the debug key.
        val releaseStore = providers.environmentVariable("THEMIS_RELEASE_KEYSTORE").orNull
        if (releaseStore != null) {
            create("release") {
                storeFile = file(releaseStore)
                storePassword = providers.environmentVariable("THEMIS_RELEASE_KEYSTORE_PASSWORD").get()
                keyAlias = providers.environmentVariable("THEMIS_RELEASE_KEY_ALIAS").get()
                keyPassword = providers.environmentVariable("THEMIS_RELEASE_KEY_PASSWORD").get()
            }
        }
    }

    buildTypes {
        debug {
            // Development only: a fixed extra admin PIN in case the server is lost. Never in release.
            buildConfigField("String", "DEV_ADMIN_PIN", "\"123456\"")
            // Unused code goes here too, or the file is three times the size. Names stay readable.
            isMinifyEnabled = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro", "proguard-debug.pro")
        }
        release {
            buildConfigField("String", "DEV_ADMIN_PIN", "\"\"")
            isMinifyEnabled = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release") ?: signingConfigs.getByName("debug")
        }
    }
    // Native libraries for four kinds of processor: compressed, they take 9 MB instead of 22.
    packaging { jniLibs.useLegacyPackaging = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    // Setup command templates shared with the web UI (shared/guides/device-owner.json).
    sourceSets.getByName("main").assets.directories.add(rootDir.resolve("../../shared/guides").path)
    // The custom game host script shared with the web console (shared/games/host.js).
    sourceSets.getByName("main").assets.directories.add(rootDir.resolve("../../shared/games").path)
    // The look shared by all apps (shared/brand/look.json, docs/spec/branding.md); the font is in res/font.
    sourceSets.getByName("main").assets.directories.add(rootDir.resolve("../../shared/brand").path)
    androidResources.ignoreAssetsPatterns += listOf("!make.mjs", "!name.json", "!look.ts", "!heading.woff2", "!heading-LICENSE.txt")
    // Offers the app's languages in Android's per-app language setting.
    androidResources { generateLocaleConfig = true }
    // The app's own code runs on the JVM in a simulated Android (Robolectric).
    testOptions { unitTests.isIncludeAndroidResources = true }
    buildFeatures {
        compose = true
        resValues = true
        buildConfig = true
    }
}

dependencies {
    implementation(project(":domain"))
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.activity.compose)
    implementation(platform(libs.compose.bom))
    implementation(libs.compose.ui)
    implementation(libs.compose.material3)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.okhttp)
    implementation(libs.zxing.embedded)
    implementation(libs.libadb)
    implementation(libs.conscrypt.android)
    implementation(libs.bouncycastle.pkix)
    implementation(libs.wireguard.tunnel)
    implementation(libs.firebase.messaging)
    implementation(libs.unifiedpush.connector)
    // Firebase pulls an old Fragment; ActivityResult APIs need 1.3+.
    implementation(libs.androidx.fragment)
    implementation(libs.androidx.webkit)
    implementation(libs.commons.net)
    testImplementation(platform(libs.compose.bom))
    testImplementation(libs.compose.ui.test)
    testImplementation(libs.robolectric)
    testImplementation(libs.junit4)
}
