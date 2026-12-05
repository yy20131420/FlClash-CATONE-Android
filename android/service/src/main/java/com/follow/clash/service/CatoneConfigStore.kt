package com.follow.clash.service

import android.content.Context
import android.net.Uri
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import org.json.JSONObject
import java.net.Inet6Address
import java.net.InetAddress
import java.nio.charset.StandardCharsets
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

class CatoneConfig(
    val serverIp: String,
    val port: Int,
    val serverName: String,
    val userId: String,
    val token: ByteArray,
) : AutoCloseable {
    override fun close() {
        token.fill(0)
    }
}

/** Stores only AES-GCM ciphertext in app-private preferences; the key stays in Android Keystore. */
object CatoneConfigStore {
    private const val PREFERENCES = "catone_secure_v1"
    private const val CONFIG_KEY = "ciphertext"
    private const val KEY_ALIAS = "flclash_catone_config_v1"
    private const val AAD = "flclash-catone-config-v1"
    private const val TOKEN_BYTES = 32
    private const val MAX_PAYLOAD_BYTES = 8192

    /** Accepts `catone://import/<base64url-json>` or clears on `catone://clear`. */
    @Synchronized
    fun importLink(context: Context, link: String): Boolean {
        val uri = Uri.parse(link)
        require(uri.scheme == "catone") { "Not a CATONE profile link" }
        when (uri.host) {
            "clear" -> {
                context.getSharedPreferences(PREFERENCES, Context.MODE_PRIVATE)
                    .edit()
                    .remove(CONFIG_KEY)
                    .commit()
                return false
            }
            "import" -> Unit
            else -> throw IllegalArgumentException("Unsupported CATONE profile link")
        }
        val encoded = uri.lastPathSegment ?: throw IllegalArgumentException("CATONE profile payload is missing")
        val payload = try {
            Base64.decode(encoded, Base64.URL_SAFE or Base64.NO_PADDING or Base64.NO_WRAP)
        } catch (_: IllegalArgumentException) {
            throw IllegalArgumentException("CATONE profile payload is not valid base64url")
        }
        require(payload.size in 1..MAX_PAYLOAD_BYTES) { "CATONE profile payload has an invalid size" }
        val config = try {
            parsePayload(payload)
        } finally {
            payload.fill(0)
        }
        try {
            val plain = encodeConfig(config)
            try {
                val cipher = Cipher.getInstance("AES/GCM/NoPadding")
                cipher.init(Cipher.ENCRYPT_MODE, getOrCreateKey())
                cipher.updateAAD(AAD.toByteArray(StandardCharsets.UTF_8))
                val encrypted = cipher.doFinal(plain)
                val envelope = byteArrayOf(1) + cipher.iv + encrypted
                val stored = Base64.encodeToString(envelope, Base64.NO_WRAP)
                envelope.fill(0)
                encrypted.fill(0)
                check(
                    context.getSharedPreferences(PREFERENCES, Context.MODE_PRIVATE)
                        .edit()
                        .putString(CONFIG_KEY, stored)
                        .commit(),
                ) { "Unable to save CATONE profile" }
            } finally {
                plain.fill(0)
            }
        } finally {
            config.close()
        }
        return true
    }

    @Synchronized
    fun load(context: Context): CatoneConfig? {
        val stored = context.getSharedPreferences(PREFERENCES, Context.MODE_PRIVATE)
            .getString(CONFIG_KEY, null) ?: return null
        val envelope = try {
            Base64.decode(stored, Base64.NO_WRAP)
        } catch (_: IllegalArgumentException) {
            throw IllegalStateException("Stored CATONE profile is corrupt")
        }
        require(envelope.size >= 1 + 12 + 16 && envelope[0].toInt() == 1) {
            "Stored CATONE profile version is unsupported"
        }
        val iv = envelope.copyOfRange(1, 13)
        val encrypted = envelope.copyOfRange(13, envelope.size)
        envelope.fill(0)
        val plain = try {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, getOrCreateKey(), GCMParameterSpec(128, iv))
            cipher.updateAAD(AAD.toByteArray(StandardCharsets.UTF_8))
            cipher.doFinal(encrypted)
        } catch (_: Exception) {
            throw IllegalStateException("Stored CATONE profile cannot be decrypted; import it again")
        } finally {
            iv.fill(0)
            encrypted.fill(0)
        }
        return try {
            parsePayload(plain)
        } finally {
            plain.fill(0)
        }
    }

    @Synchronized
    fun clear(context: Context) {
        context.getSharedPreferences(PREFERENCES, Context.MODE_PRIVATE)
            .edit()
            .remove(CONFIG_KEY)
            .commit()
    }

    private fun parsePayload(payload: ByteArray): CatoneConfig {
        val json = try {
            JSONObject(String(payload, StandardCharsets.UTF_8))
        } catch (_: Exception) {
            throw IllegalArgumentException("CATONE profile JSON is invalid")
        }
        require(json.optInt("version", -1) == 1) { "Unsupported CATONE profile version" }
        val serverIp = json.optString("server_ip", "").trim()
        require(isNumericIp(serverIp)) { "CATONE server_ip must be a numeric IPv4 or IPv6 address" }
        val port = json.optInt("port", -1)
        require(port in 1..65535) { "CATONE server port is out of range" }
        val serverName = json.optString("server_name", "").trim()
        require(serverName.isNotEmpty() && serverName.length <= 253 && serverName.none { it.isWhitespace() }) {
            "CATONE TLS server_name is invalid"
        }
        val userId = json.optString("user_id", "")
        val userIdBytes = userId.toByteArray(StandardCharsets.UTF_8)
        require(userIdBytes.isNotEmpty() && userIdBytes.size <= 64 && userId.none { Character.isISOControl(it) }) {
            userIdBytes.fill(0)
            "CATONE user_id must be 1..64 UTF-8 bytes without control characters"
        }
        userIdBytes.fill(0)
        val token = try {
            Base64.decode(
                json.optString("token", ""),
                Base64.URL_SAFE or Base64.NO_PADDING or Base64.NO_WRAP,
            )
        } catch (_: IllegalArgumentException) {
            throw IllegalArgumentException("CATONE token must be base64url")
        }
        require(token.size == TOKEN_BYTES) {
            token.fill(0)
            "CATONE token must decode to exactly 32 bytes"
        }
        return CatoneConfig(serverIp, port, serverName, userId, token)
    }

    private fun encodeConfig(config: CatoneConfig): ByteArray {
        val token = Base64.encodeToString(config.token, Base64.URL_SAFE or Base64.NO_PADDING or Base64.NO_WRAP)
        return JSONObject()
            .put("version", 1)
            .put("server_ip", config.serverIp)
            .put("port", config.port)
            .put("server_name", config.serverName)
            .put("user_id", config.userId)
            .put("token", token)
            .toString()
            .toByteArray(StandardCharsets.UTF_8)
    }

    private fun isNumericIp(value: String): Boolean {
        if (value.isEmpty() || '%' in value) return false
        return try {
            if (':' in value) {
                InetAddress.getByName(value) is Inet6Address
            } else {
                val pieces = value.split('.')
                pieces.size == 4 && pieces.all { piece ->
                    piece.isNotEmpty() && piece.all(Char::isDigit) && piece.toIntOrNull() in 0..255
                }
            }
        } catch (_: Exception) {
            false
        }
    }

    private fun getOrCreateKey(): SecretKey {
        val keyStore = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (keyStore.getKey(KEY_ALIAS, null) as? SecretKey)?.let { return it }
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        generator.init(
            KeyGenParameterSpec.Builder(
                KEY_ALIAS,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setRandomizedEncryptionRequired(true)
                .build(),
        )
        return generator.generateKey()
    }
}
