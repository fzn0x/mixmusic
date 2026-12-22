# discordphone's C, in builds that have Discord's Social SDK alone
# (build.gradle.kts, #1151): libdiscordphone.so, the JNI of the module's
# Kotlin over the SDK's C API, linked to the SDK's own library, which the
# SDK's AAR brings by Prefab with its headers. Its symbols stay hidden but
# for the JNI.
cmake_minimum_required(VERSION 3.22)
project(discordphone C)

find_package(discord_partner_sdk REQUIRED CONFIG)

add_library(discordphone SHARED discordphone.c)
set_target_properties(discordphone PROPERTIES C_STANDARD 11 C_VISIBILITY_PRESET hidden)
target_compile_options(discordphone PRIVATE -Wall -Werror)
target_link_libraries(discordphone PRIVATE discord_partner_sdk::discord_partner_sdk)
# Linked for 16 KB pages, which Android 15 and later devices may have,
# with any NDK: before r28 the NDK links for 4 KB pages by default.
target_link_options(discordphone PRIVATE "-Wl,-z,max-page-size=16384")
