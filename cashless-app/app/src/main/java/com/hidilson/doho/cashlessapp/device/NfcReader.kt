package com.hidilson.doho.cashlessapp.device

import android.app.Activity
import android.nfc.NfcAdapter
import android.nfc.Tag

/** Lê o UID dos cartões. [onCard] é chamado na thread principal. */
class NfcReader(private val activity: Activity, private val onCard: (uid: String, isMifareClassic: Boolean) -> Unit) : NfcAdapter.ReaderCallback {
    private val adapter: NfcAdapter? = NfcAdapter.getDefaultAdapter(activity)
    val problem: String?
        get() = when {
            adapter == null -> "Este aparelho não tem NFC. Use o QR ou o número."
            !adapter.isEnabled -> "O NFC está desligado. Ligue-o nas definições do aparelho."
            else -> null
        }

    fun start() {
        val flags = NfcAdapter.FLAG_READER_NFC_A or NfcAdapter.FLAG_READER_SKIP_NDEF_CHECK
        runCatching { adapter?.enableReaderMode(activity, this, flags, null) }
    }

    fun stop() {
        runCatching { adapter?.disableReaderMode(activity) }
    }

    override fun onTagDiscovered(tag: Tag) {
        val uid = tag.id.joinToString("") { "%02X".format(it) }
        val classic = tag.techList.any { it.endsWith("MifareClassic") }
        activity.runOnUiThread { onCard(uid, classic) }
    }
}
