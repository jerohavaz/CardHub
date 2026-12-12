package cardwise.api

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// Requests

@Serializable
internal data class ChallengeRequest(
    val email: String,
)

@Serializable
internal data class VerifyRequest(
    @SerialName("challenge_id") val challengeId: String,
    val code: String,
)

@Serializable
internal data class RefreshRequest(
    @SerialName("refresh_token") val refreshToken: String,
)

@Serializable
internal data class UsernameRequest(
    val username: String,
)

// Responses

@Serializable
data class Challenge(
    @SerialName("challenge_id") val challengeId: String,
    @SerialName("expires_in") val expiresIn: Int,
    @SerialName("resend_after") val resendAfter: Int,
)

@Serializable
data class Session(
    @SerialName("access_token") val accessToken: String,
    @SerialName("refresh_token") val refreshToken: String,
    @SerialName("onboarding_required") val onboardingRequired: Boolean,
)

@Serializable
data class Tokens(
    @SerialName("access_token") val accessToken: String,
    @SerialName("refresh_token") val refreshToken: String,
)

@Serializable
data class User(
    @SerialName("user_id") val userId: String,
    val email: String,
    val username: String?,
    @SerialName("onboarding_required") val onboardingRequired: Boolean,
)

@Serializable
internal data class UsernameResponse(
    val username: String,
)
