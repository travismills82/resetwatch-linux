plugins {
    id("com.android.application") version "9.3.1"
    id("org.jetbrains.kotlin.plugin.compose") version "2.4.10"
}

val previewVersion = "1.1.0-android.3"
val repository = rootDir.parentFile
val nativeOutput = layout.buildDirectory.dir("generated/resetwatch")
val buildMonitor = tasks.register<Exec>("buildMonitor") {
    workingDir(repository)
    inputs.property("version", previewVersion)
    inputs.files(fileTree(repository) {
        include("*.go", "*.c", "go.mod", "go.sum", "scripts/android-native.sh", "LICENSE")
        exclude("*_test.go")
    })
    inputs.property("ndkHome", providers.environmentVariable("ANDROID_NDK_HOME").orElse(""))
    inputs.property("goVersion", providers.exec { commandLine("go", "version") }.standardOutput.asText)
    outputs.dir(nativeOutput)
    commandLine("bash", "scripts/android-native.sh", nativeOutput.get().asFile, previewVersion)
}

val branding = tasks.register<Sync>("branding") {
    from(repository.resolve("assets/io.github.travismills82.ResetWatch.png")) {
        rename { "ic_brand.png" }
        into("drawable-nodpi")
    }
    into(layout.buildDirectory.dir("generated/brand"))
}

android {
    namespace = "io.github.travismills82.resetwatch"
    compileSdk = 37
    defaultConfig {
        applicationId = "io.github.travismills82.resetwatch"
        minSdk = 26
        targetSdk = 37
        versionCode = 1010003
        versionName = previewVersion
        ndk { abiFilters += setOf("arm64-v8a", "x86_64") }
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            versionNameSuffix = "-debug"
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
        }
        create("preview") {
            initWith(getByName("release"))
            applicationIdSuffix = ".preview"
            matchingFallbacks += "release"
        }
    }
    sourceSets["main"].apply {
        jniLibs.directories.add(nativeOutput.get().dir("jniLibs").asFile.absolutePath)
        assets.directories.add(nativeOutput.get().dir("assets").asFile.absolutePath)
        res.directories.add(layout.buildDirectory.dir("generated/brand").get().asFile.absolutePath)
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
}

tasks.named("preBuild") { dependsOn(buildMonitor, branding) }

dependencies {
    implementation("androidx.core:core-ktx:1.18.0")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.compose.material3:material3:1.4.0")
    implementation("androidx.compose.foundation:foundation:1.11.4")
    implementation("androidx.compose.ui:ui:1.11.4")
    implementation("androidx.compose.material:material-icons-core:1.7.8")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.11.0")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
    androidTestImplementation("androidx.test:runner:1.7.0")
}
