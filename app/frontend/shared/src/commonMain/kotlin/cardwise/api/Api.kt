package cardwise.api

import cardwise.auth.TokenStore
import io.ktor.client.call.body
import io.ktor.client.plugins.auth.authProvider
import io.ktor.client.plugins.auth.providers.BearerAuthProvider
import io.ktor.client.request.get
import io.ktor.client.request.post
import io.ktor.client.request.setBody

/**
 * Calls the backend endpoints.
 * Every function throws an exception if the request fails.
 *
 * @param baseUrl backend address ending with "/", e.g. "http://10.0.2.2:8080/"
 * @param store where the tokens are stored
 */
class Api(baseUrl: String, private val store: TokenStore) {

    private val client = createClient(baseUrl, store)

    /** Sends a 6-digit sign-in code to the email address. */
    suspend fun requestCode(email: String): Challenge =
        client.post("v1/auth/challenge") {
            setBody(ChallengeRequest(email))
        }.body()

    /** Checks the code and stores the tokens. */
    suspend fun verify(challengeId: String, code: String): Session {
        val session: Session = client.post("v1/auth/verify") {
            setBody(VerifyRequest(challengeId, code))
        }.body()
        store.save(Tokens(session.accessToken, session.refreshToken))
        resetTokens()
        return session
    }

    /** Returns the signed-in user. */
    suspend fun me(): User =
        client.get("v1/users/me").body()

    /** Sets the username during onboarding and returns it. */
    suspend fun setUsername(username: String): String =
        client.post("v1/users/me/username") {
            setBody(UsernameRequest(username))
        }.body<UsernameResponse>().username

    /** Ends the session on the backend and deletes the local tokens. */
    suspend fun logout() {
        val tokens = store.load()
        try {
            if (tokens != null) {
                client.post("v1/auth/logout") {
                    setBody(RefreshRequest(tokens.refreshToken))
                }
            }
        } finally {
            store.clear()
            resetTokens()
        }
    }

    /** Makes the client load the tokens from the store again. */
    private fun resetTokens() {
        client.authProvider<BearerAuthProvider>()?.clearToken()
    }
}
