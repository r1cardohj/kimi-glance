plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "kimi_glance.modules.androidwidget"
}

dependencies {
    implementation("androidx.work:work-runtime-ktx:2.10.3")
}
