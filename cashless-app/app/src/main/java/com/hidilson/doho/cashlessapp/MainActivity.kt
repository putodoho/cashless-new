package com.hidilson.doho.cashlessapp

import android.os.Bundle
import android.view.View
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.viewModels
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.hidilson.doho.cashlessapp.device.NfcReader
import com.hidilson.doho.cashlessapp.ui.App
import com.hidilson.doho.cashlessapp.ui.CashlessTheme

class MainActivity : ComponentActivity() {
    val model: AppModel by viewModels()
    private lateinit var nfc: NfcReader
    private var nfcProblem by mutableStateOf<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        // Vários operadores usam o mesmo aparelho: o telemóvel não pode guardar passwords nem o PIN do supervisor.
        window.decorView.importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
        nfc = NfcReader(this, model::onNfc)
        setContent {
            // Voltar nunca fecha a app nem interrompe uma operação.
            BackHandler { model.back() }
            CashlessTheme { App(model, nfcProblem) }
        }
    }

    override fun onResume() {
        super.onResume()
        nfcProblem = nfc.problem
        nfc.start()
    }

    override fun onPause() {
        nfc.stop()
        super.onPause()
    }
}
