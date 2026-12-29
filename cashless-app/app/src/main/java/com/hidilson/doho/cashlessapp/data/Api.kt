package com.hidilson.doho.cashlessapp.data

import com.google.gson.Gson
import com.google.gson.JsonObject
import com.hidilson.doho.cashlessapp.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.util.concurrent.TimeUnit

/** O servidor respondeu e recusou. Com [code] preenchido, é certo que nada foi feito. */
class ApiException(val status: Int, val code: String, message: String) : Exception(message)

class Api(private val store: Store, private val baseUrl: String = BuildConfig.API_URL) {
    val gson = Gson()

    // Sem repetição automática do OkHttp: quem decide repetir é a app, com a mesma chave.
    private val http = OkHttpClient.Builder()
        .connectTimeout(8, TimeUnit.SECONDS).readTimeout(15, TimeUnit.SECONDS).callTimeout(20, TimeUnit.SECONDS)
        // Uma ligação parada pode ter sido fechada pelo servidor ou pela rede móvel: o OkHttp abre outra.
        // Repetir é seguro: vendas, recargas, devoluções e cancelamentos levam uma chave única.
        .retryOnConnectionFailure(true).build()

    suspend inline fun <reified T> get(path: String): T = gson.fromJson(call("GET", path, null), T::class.java)
    suspend inline fun <reified T> post(path: String, body: Any): T = gson.fromJson(call("POST", path, gson.toJson(body)), T::class.java)

    suspend fun call(method: String, path: String, json: String?): String = withContext(Dispatchers.IO) {
        val request = Request.Builder().url(baseUrl + path)
            .method(method, json?.toRequestBody("application/json".toMediaType()))
            .apply {
                store.token?.let { header("Authorization", "Bearer $it") }
                store.terminalKey?.let { header("X-Terminal-Key", it) }
            }.build()
        http.newCall(request).execute().use { r ->
            val text = r.body.string()
            val o = runCatching { gson.fromJson(text, JsonObject::class.java) }.getOrNull()
            // Um Wi-Fi com página de entrada responde 200 com HTML: não é resposta da API.
            if (r.isSuccessful) return@use if (o != null) text else throw IOException("Resposta inválida")
            val code = o?.get("code")?.asString
            // Erros 5xx ou páginas de um proxy não dizem se a operação foi feita.
            if (code == null || r.code >= 500) throw IOException("HTTP ${r.code}")
            throw ApiException(r.code, code, (o.get("error")?.asString ?: "Erro ${r.code}").replaceFirstChar(Char::uppercase))
        }
    }
}
