package com.hidilson.doho.cashlessapp.data

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.core.content.edit
import com.google.gson.Gson
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** Dados locais. A chave do terminal e a sessão ficam cifradas com o Keystore do Android. */
class Store(context: Context) {
    private val prefs = context.getSharedPreferences("cashless", Context.MODE_PRIVATE)

    var terminalKey by Secret("terminal_key")
    var token by Secret("token")

    var internalCopy: Boolean
        get() = prefs.getBoolean("internal_copy", true)
        set(v) = prefs.edit { putBoolean("internal_copy", v) }

    // commit = true: tem de estar em disco antes de o pedido sair para a rede.
    var pending: Pending?
        get() = prefs.getString("pending", null)?.let { Gson().fromJson(it, Pending::class.java) }
        set(v) = prefs.edit(commit = true) { if (v == null) remove("pending") else putString("pending", Gson().toJson(v)) }

    private fun key(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey("cashless", null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(
                KeyGenParameterSpec.Builder("cashless", KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build()
            )
            generateKey()
        }
    }

    private inner class Secret(private val name: String) {
        private var cached: String? = null

        operator fun getValue(o: Any?, p: Any?): String? = cached ?: prefs.getString(name, null)?.let {
            runCatching {
                val raw = Base64.decode(it, Base64.NO_WRAP)
                val c = Cipher.getInstance("AES/GCM/NoPadding")
                c.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, raw, 0, 12))
                String(c.doFinal(raw, 12, raw.size - 12))
            }.getOrNull()
        }.also { cached = it }

        operator fun setValue(o: Any?, p: Any?, v: String?) {
            cached = v
            if (v == null) return prefs.edit { remove(name) }
            val c = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, key()) }
            prefs.edit { putString(name, Base64.encodeToString(c.iv + c.doFinal(v.toByteArray()), Base64.NO_WRAP)) }
        }
    }
}
