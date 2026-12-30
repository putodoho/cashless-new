package com.hidilson.doho.cashlessapp.device

import android.app.Activity
import android.nfc.NfcAdapter
import android.nfc.Tag
import android.nfc.tech.NfcA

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

    private companion object {
        val CLASSIC_SAK = setOf(0x08, 0x18, 0x88)
    }

    override fun onTagDiscovered(tag: Tag) {
        val uid = tag.id.joinToString("") { "%02X".format(it) }
        // Muitos telemóveis não sabem ler o interior de um MIFARE Classic e não o anunciam, mas o
        // tipo que o próprio cartão declara (SAK) chega para o reconhecer. A app só usa o UID.
        val sak = NfcA.get(tag)?.sak?.toInt()
        val classic = tag.techList.any { it.endsWith("MifareClassic") } || sak in CLASSIC_SAK
        activity.runOnUiThread { onCard(uid, classic) }
    }
}
