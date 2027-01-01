plugins { id("com.android.application") }

android {
    namespace = "org.zapret.platform"
    compileSdk = 37
    compileSdkMinor = 0
    defaultConfig {
        applicationId = "org.zapret.platform"
        minSdk = 30
        targetSdk = 35
        versionCode = 2
        versionName = "0.1.0-dev.1"
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}
