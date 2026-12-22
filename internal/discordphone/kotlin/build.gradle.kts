// The Kotlin of the native module discordphone: an Android library, which mygo
// build adds to the app's Gradle build. The build sets its SDK levels, Java
// and Kotlin, and its dependency on MyGo's host library (dev.mygo), which
// brings coroutines, and its NDK and ABIs, which its C builds for.
//
// Discord's Social SDK comes in only where MIXMUSIC_DISCORD_SDK names the
// folder of the SDK, unzipped, as Discord's developer portal gives it
// (#1151): its AAR, by Prefab, the C shim over its C API (src/main/c),
// its notices among the app's assets, and the manifest that strips what
// the SDK asks for voice chat (src/discord). Discord's terms let the SDK
// ship inside the app, never in this repository. Without it, the same
// Kotlin builds, reaching the SDK by reflection, and the module answers
// that it can't. The TV build never takes it: there's no Discord app for
// TVs.
import com.android.build.api.variant.LibraryAndroidComponentsExtension

plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.android")
}

// tvBuild tells that Go builds with the tag tv, MixMusic's TV build, which
// GOFLAGS gives mygo build: -tags=tv, among others or alone.
val tvBuild = providers.environmentVariable("GOFLAGS").orNull.orEmpty().split(' ').any {
    it.removePrefix("-").removePrefix("-").startsWith("tags=") && "tv" in it.substringAfter('=').split(',')
}

// discordSdk is the folder of Discord's Social SDK, unzipped, or null.
val discordSdk: File? = providers.environmentVariable("MIXMUSIC_DISCORD_SDK").orNull
    ?.takeIf { it.isNotBlank() && !tvBuild }?.let { file(it) }

val discordAar = discordSdk?.resolve("lib/release/discord_partner_sdk.aar")
val discordNotices = discordSdk?.resolve("License-Notices.txt")
if (discordSdk != null) {
    for (f in listOf(discordAar!!, discordNotices!!)) {
        if (!f.isFile) throw GradleException("MIXMUSIC_DISCORD_SDK names $discordSdk, which has no $f: unzip Discord's Social SDK there")
    }
}

android {
    namespace = "com.github.fzn0x.mixmusic.internal.discordphone"
    defaultConfig {
        // The SDK's Java, reached by reflection, and the shim's JNI.
        consumerProguardFiles("consumer-rules.pro")
    }
    if (discordSdk != null) {
        buildFeatures { prefab = true }
        externalNativeBuild {
            cmake { path = file("src/main/c/CMakeLists.txt") }
        }
        sourceSets.getByName("main") {
            manifest.srcFile("src/discord/AndroidManifest.xml")
        }
    }
}

// DiscordNotices puts the SDK's notices among the app's assets, as
// discordphone/License-Notices.txt, which Settings › About shows.
abstract class DiscordNotices : DefaultTask() {
    @get:InputFile
    abstract val notices: RegularFileProperty

    @get:OutputDirectory
    abstract val assets: DirectoryProperty

    @TaskAction
    fun copy() {
        val dir = assets.get().asFile.resolve("discordphone")
        dir.deleteRecursively()
        dir.mkdirs()
        notices.get().asFile.copyTo(dir.resolve("License-Notices.txt"))
    }
}

if (discordNotices != null) {
    val notices = tasks.register<DiscordNotices>("discordNotices") {
        notices.set(discordNotices)
        assets.set(layout.buildDirectory.dir("generated/discordNotices"))
    }
    extensions.configure<LibraryAndroidComponentsExtension> {
        onVariants { it.sources.assets?.addGeneratedSourceDirectory(notices, DiscordNotices::assets) }
    }
}

dependencies {
    if (discordAar != null) implementation(files(discordAar))
}
