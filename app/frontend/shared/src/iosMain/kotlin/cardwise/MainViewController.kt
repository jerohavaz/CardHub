package cardwise

import androidx.compose.runtime.remember
import androidx.compose.ui.window.ComposeUIViewController
import cardwise.auth.ApiAuthService
import cardwise.auth.IosTokenStore

// Local backend as seen from the iOS simulator.
private const val BaseUrl = "http://localhost:8080/"

fun MainViewController() = ComposeUIViewController {
    App(remember { ApiAuthService(BaseUrl, IosTokenStore()) })
}
