package cardwise.api

import cardwise.auth.TokenStore
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.plugins.ClientRequestException
import io.ktor.client.plugins.auth.Auth
import io.ktor.client.plugins.auth.providers.BearerTokens
import io.ktor.client.plugins.auth.providers.bearer
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.plugins.defaultRequest
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.http.ContentType
import io.ktor.http.contentType
import io.ktor.serialization.kotlinx.json.json
import kotlinx.serialization.json.Json

/**
 * Creates the HTTP client for the backend.
 *
 * @param baseUrl backend address ending with "/", e.g. "http://10.0.2.2:8080/"
 * @param store where the tokens are loaded from and saved to
 */
internal fun createClient(baseUrl: String, store: TokenStore): HttpClient = HttpClient {
    // Throw an exception for every response that is not 2xx.
    expectSuccess = true

    install(ContentNegotiation) {
        json(Json { ignoreUnknownKeys = true })
    }

    defaultRequest {
        url(baseUrl)
        contentType(ContentType.Application.Json)
    }

    install(Auth) {
        bearer {
            // Send the access token with every request.
            sendWithoutRequest { true }

            loadTokens {
                store.load()?.let { BearerTokens(it.accessToken, it.refreshToken) }
            }

            // Called on 401: get new tokens with the refresh token.
            refreshTokens {
                val refreshToken = oldTokens?.refreshToken ?: return@refreshTokens null
                try {
                    val tokens: Tokens = client.post("v1/auth/refresh") {
                        markAsRefreshTokenRequest()
                        setBody(RefreshRequest(refreshToken))
                    }.body()
                    store.save(tokens)
                    BearerTokens(tokens.accessToken, tokens.refreshToken)
                } catch (e: ClientRequestException) {
                    // Refresh token is invalid or expired: the user is signed out.
                    store.clear()
                    null
                }
            }
        }
    }
}
