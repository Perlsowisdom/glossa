plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// scripts/build-android.sh puts the Go core (libs/glossa.aar) and the interface (assets/) in place first.
android {
    namespace = "io.github.perlsowisdom.glossa"
    compileSdk = 36
    defaultConfig {
        applicationId = "io.github.perlsowisdom.glossa"
        minSdk = 26
        targetSdk = 36
        versionCode = 1
        versionName = "trial"
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions {
        jvmTarget = "17"
    }
}

dependencies {
    implementation(files("libs/glossa.aar"))
    implementation("androidx.activity:activity-ktx:1.10.1")
    implementation("androidx.core:core-ktx:1.16.0")
    implementation("androidx.webkit:webkit:1.14.0")
}
