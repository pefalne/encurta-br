from datetime import timedelta

from django.contrib.auth import get_user_model
from django.test import TestCase, override_settings
from django.utils import timezone

from links.forms import LinkForm
from links.models import Link


@override_settings(ENCURTA_URL_BASE="http://localhost:8080")
class LinkFormTests(TestCase):
    def formulario(self, **dados):
        base = {"url_destino": "https://exemplo.com.br", "codigo": "", "titulo": "", "expira_em": ""}
        base.update(dados)
        return LinkForm(data=base)

    def test_url_valida(self):
        form = self.formulario(url_destino="https://exemplo.com.br/pagina?x=1")
        self.assertTrue(form.is_valid(), form.errors)

    def test_completa_https_quando_falta_esquema(self):
        form = self.formulario(url_destino="exemplo.com.br/caminho")
        self.assertTrue(form.is_valid(), form.errors)
        self.assertEqual(form.cleaned_data["url_destino"], "https://exemplo.com.br/caminho")

    def test_bloqueia_esquemas_perigosos(self):
        perigosas = [
            "javascript:alert(1)",
            "JavaScript:alert(document.cookie)",
            " java\tscript:alert(1)",
            "data:text/html;base64,PHNjcmlwdD4=",
            "vbscript:msgbox(1)",
            "file:///etc/passwd",
        ]
        for url in perigosas:
            with self.subTest(url=url):
                form = self.formulario(url_destino=url)
                self.assertFalse(form.is_valid())
                self.assertIn("url_destino", form.errors)

    def test_recusa_outros_esquemas(self):
        for url in ["ftp://exemplo.com/arquivo", "mailto:alguem@exemplo.com", "tel:+5581999999999"]:
            with self.subTest(url=url):
                self.assertFalse(self.formulario(url_destino=url).is_valid())

    def test_recusa_url_invalida(self):
        for url in ["", "https://", "não é url", "https://exemplo"]:
            with self.subTest(url=url):
                self.assertFalse(self.formulario(url_destino=url).is_valid())

    def test_recusa_laco_com_o_proprio_encurtador(self):
        form = self.formulario(url_destino="http://localhost:8080/abc")
        self.assertFalse(form.is_valid())

    def test_codigo_personalizado(self):
        self.assertTrue(self.formulario(codigo="minha-campanha_2026").is_valid())
        for ruim in ["ab", "com espaço", "ação", "a" * 33, "barra/no/meio"]:
            with self.subTest(codigo=ruim):
                self.assertFalse(self.formulario(codigo=ruim).is_valid())

    def test_codigo_reservado(self):
        for reservado in ["saude", "ADMIN", "painel"]:
            with self.subTest(codigo=reservado):
                self.assertFalse(self.formulario(codigo=reservado).is_valid())

    def test_codigo_duplicado(self):
        usuario = get_user_model().objects.create_user("ana", password="senha-forte-123")
        Link.objects.create(usuario=usuario, codigo="repetido", url_destino="https://a.com")
        form = self.formulario(codigo="repetido")
        self.assertFalse(form.is_valid())
        self.assertIn("já está em uso", str(form.errors["codigo"]))

    def test_expiracao_no_passado(self):
        ontem = (timezone.localtime() - timedelta(days=1)).strftime("%Y-%m-%dT%H:%M")
        amanha = (timezone.localtime() + timedelta(days=1)).strftime("%Y-%m-%dT%H:%M")
        self.assertFalse(self.formulario(expira_em=ontem).is_valid())
        self.assertTrue(self.formulario(expira_em=amanha).is_valid())

    def test_edicao_nao_permite_trocar_codigo(self):
        usuario = get_user_model().objects.create_user("bia", password="senha-forte-123")
        link = Link.objects.create(usuario=usuario, codigo="fixo", url_destino="https://a.com")
        form = LinkForm(instance=link)
        self.assertNotIn("codigo", form.fields)
