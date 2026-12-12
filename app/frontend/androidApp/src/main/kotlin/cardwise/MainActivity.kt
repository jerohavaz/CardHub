package cardwise

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.remember
import cardwise.auth.AndroidTokenStore
import cardwise.auth.ApiAuthService

// Local backend through a port forward: run `adb reverse tcp:8080 tcp:8080` after the emulator has started.
private const val BaseUrl = "http://localhost:8080/"

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)

        setContent {
            App(remember { ApiAuthService(BaseUrl, AndroidTokenStore(applicationContext)) })
        }
    }
}
