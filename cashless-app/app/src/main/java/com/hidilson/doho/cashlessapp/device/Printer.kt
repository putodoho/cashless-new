package com.hidilson.doho.cashlessapp.device

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.os.IBinder
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import recieptservice.com.recieptservice.PrinterInterface

/** Impressora interna do terminal Senraise. */
class Printer(private val context: Context) {
    companion object {
        /** Os testes no aparelho desligam a impressora para não gastar papel. */
        @Volatile var enabled = true
        private const val PKG = "recieptservice.com.recieptservice"
    }

    /** Só os terminais com impressora têm este serviço. Num telemóvel, a app nunca fala em imprimir. */
    val exists: Boolean = runCatching { context.packageManager.getPackageInfo(PKG, 0) }.isSuccess

    private val mutex = Mutex()

    /** Devolve false se não foi possível enviar para a impressora. Ela não informa se falta papel. */
    suspend fun print(lines: List<Line>): Boolean = mutex.withLock {
        if (!enabled) return@withLock true
        val ready = CompletableDeferred<IBinder?>()
        val connection = object : ServiceConnection {
            override fun onServiceConnected(n: ComponentName?, b: IBinder?) { ready.complete(b) }
            override fun onServiceDisconnected(n: ComponentName?) {}
            override fun onNullBinding(n: ComponentName?) { ready.complete(null) }
        }
        val bound = runCatching {
            context.bindService(Intent().setClassName(PKG, "$PKG.service.PrinterService"), connection, Context.BIND_AUTO_CREATE)
        }.getOrDefault(false)
        try {
            val service = if (bound) withTimeoutOrNull(4000) { ready.await() } else null
            service != null && withContext(Dispatchers.IO) { runCatching { write(PrinterInterface.Stub.asInterface(service), lines) }.isSuccess }
        } finally {
            runCatching { context.unbindService(connection) }
        }
    }

    private fun write(p: PrinterInterface, lines: List<Line>) {
        p.beginWork()
        for (l in lines) when (l) {
            is Line.Text -> {
                p.setAlignment(if (l.center) 1 else 0)
                p.setTextBold(l.bold)
                p.setTextSize(l.size)
                p.printText(l.text + "\n")
            }
            is Line.Row -> {
                p.setTextBold(l.bold)
                p.setTextSize(l.size)
                p.printTableText(arrayOf(l.left, l.right), intArrayOf(1, 1), intArrayOf(0, 2))
            }
            is Line.Qr -> {
                p.setAlignment(1)
                p.printQRCode(l.data, 6, 1)
                p.nextLine(1)
            }
            Line.Rule -> {
                p.setAlignment(0)
                p.setTextBold(false)
                p.setTextSize(18f)
                p.printText("--------------------------------\n")
            }
        }
        p.nextLine(4)
        p.endWork()
    }
}
