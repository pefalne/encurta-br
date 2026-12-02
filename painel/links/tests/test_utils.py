from django.test import SimpleTestCase

from links.utils import ALFABETO, bandeira, classificar_dispositivo, dominio_do_referer, gerar_codigo, nome_do_pais


class GerarCodigoTests(SimpleTestCase):
    def test_tamanho_e_alfabeto(self):
        codigo = gerar_codigo()
        self.assertEqual(len(codigo), 7)
        self.assertTrue(all(c in ALFABETO for c in codigo))

    def test_sem_caracteres_ambiguos(self):
        for ambiguo in "0O1lI":
            self.assertNotIn(ambiguo, ALFABETO)


class DispositivoTests(SimpleTestCase):
    def test_classificacao(self):
        casos = {
            "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) Mobile/15E148": "Celular",
            "Mozilla/5.0 (Linux; Android 14; SM-A546E) Chrome/131.0 Mobile Safari/537.36": "Celular",
            "Mozilla/5.0 (Linux; Android 13; SM-X200) Chrome/131.0 Safari/537.36": "Tablet",
            "Mozilla/5.0 (iPad; CPU OS 17_6 like Mac OS X)": "Tablet",
            "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/131.0": "Computador",
            "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_6)": "Computador",
            "Mozilla/5.0 (compatible; Googlebot/2.1)": "Robô",
            "curl/8.7.1": "Robô",
            "WhatsApp/2.24.25.78 A": "Robô",
            "": "Desconhecido",
        }
        for ua, esperado in casos.items():
            with self.subTest(ua=ua):
                self.assertEqual(classificar_dispositivo(ua), esperado)


class RefererPaisTests(SimpleTestCase):
    def test_dominio(self):
        self.assertEqual(dominio_do_referer(""), "Acesso direto")
        self.assertEqual(dominio_do_referer("https://www.google.com/search?q=x"), "google.com")
        self.assertEqual(dominio_do_referer("lixo"), "Outros")

    def test_pais(self):
        self.assertEqual(nome_do_pais("br"), "Brasil")
        self.assertEqual(nome_do_pais(""), "Não informado")
        self.assertEqual(nome_do_pais("ZZ"), "ZZ")
        self.assertEqual(bandeira("BR"), "\U0001F1E7\U0001F1F7")
