# The release build's R8 keeps what discordphone reaches by name: the shim's
# JNI, which libdiscordphone.so names, and DiscordSocialSdkInit's
# setEngineActivity, which Discordphone.kt calls by reflection. The SDK's
# own rules keep the rest of com.discord, in builds that have it (#1151).
-keep class com.github.fzn0x.mixmusic.internal.discordphone.SdkNative { native <methods>; }
-keep class com.discord.socialsdk.DiscordSocialSdkInit { public static void setEngineActivity(android.app.Activity); }
