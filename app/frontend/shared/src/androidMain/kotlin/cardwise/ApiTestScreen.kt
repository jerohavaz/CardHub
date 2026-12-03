package cardwise

// TEMPORARY test screen for the API client. Do not commit.

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeContentPadding
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import cardwise.api.AndroidTokenStore
import cardwise.api.Api
import io.ktor.client.plugins.ResponseException
import io.ktor.client.statement.bodyAsText
import kotlinx.coroutines.launch

@Composable
fun ApiTestScreen() {
    val context = LocalContext.current
    val api = remember { Api("http://10.0.2.2:8080/", AndroidTokenStore(context.applicationContext)) }
    val scope = rememberCoroutineScope()

    var email by remember { mutableStateOf("test@example.com") }
    var code by remember { mutableStateOf("") }
    var username by remember { mutableStateOf("tester_1") }
    var challengeId by remember { mutableStateOf("") }
    var result by remember { mutableStateOf("") }

    fun call(action: suspend () -> Any?) {
        scope.launch {
            result = "..."
            result = try {
                "OK: ${action()}"
            } catch (e: ResponseException) {
                "Error ${e.response.status}: ${e.response.bodyAsText()}"
            } catch (e: Exception) {
                "Error: $e"
            }
        }
    }

    Column(
        Modifier.safeContentPadding().padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text("API test (temporary)")
        OutlinedTextField(email, { email = it }, label = { Text("Email") })
        Button(onClick = { call { api.requestCode(email).also { challengeId = it.challengeId } } }) {
            Text("1. Request code")
        }
        OutlinedTextField(code, { code = it }, label = { Text("Code from backend log") })
        Button(onClick = { call { api.verify(challengeId, code) } }) { Text("2. Verify") }
        Button(onClick = { call { api.me() } }) { Text("3. Me") }
        OutlinedTextField(username, { username = it }, label = { Text("Username") })
        Button(onClick = { call { api.setUsername(username) } }) { Text("4. Set username") }
        Button(onClick = { call { api.logout(); "signed out" } }) { Text("5. Logout") }
        Text(result)
    }
}
