from datetime import timedelta

from django.contrib.auth import get_user_model
from django.core.management import call_command
from django.test import TestCase, override_settings
from django.urls import reverse
from django.utils import timezone

from links import estatisticas
from links.models import Clique, Link


@override_settings(ENCURTA_URL_BASE="http://localhost:8080")
class ViewsTests(TestCase):
    @classmethod
    def setUpTestData(cls):
        Usuario = get_user_model()
        cls.ana = Usuario.objects.create_user("ana", password="senha-forte-123")
        cls.beto = Usuario.objects.create_user("beto", password="senha-forte-123")
        cls.link_ana = Link.objects.create(usuario=cls.ana, codigo="da-ana", url_destino="https://ana.com.br")

    def setUp(self):
        self.client.force_login(self.ana)

    def test_paginas_publicas(self):
        self.client.logout()
        for nome in ["inicio", "entrar", "cadastro"]:
            with self.subTest(pagina=nome):
                self.assertEqual(self.client.get(reverse(nome)).status_code, 200)
        self.assertEqual(self.client.get(reverse("saude")).json()["status"], "ok")

    def test_painel_exige_login(self):
        self.client.logout()
        resposta = self.client.get(reverse("painel"))
        self.assertRedirects(resposta, f"{reverse('entrar')}?next={reverse('painel')}")

    def test_cadastro_cria_conta_e_entra(self):
        self.client.logout()
        resposta = self.client.post(
            reverse("cadastro"),
            {"username": "carla", "email": "", "password1": "Uma-senha-boa-2026", "password2": "Uma-senha-boa-2026"},
        )
        self.assertRedirects(resposta, reverse("painel"))
        self.assertTrue(get_user_model().objects.filter(username="carla").exists())

    def test_painel_lista_so_os_links_do_usuario(self):
        Link.objects.create(usuario=self.beto, codigo="do-beto", url_destino="https://beto.com")
        resposta = self.client.get(reverse("painel"))
        self.assertContains(resposta, "da-ana")
        self.assertNotContains(resposta, "do-beto")

    def test_criar_link_com_codigo_aleatorio(self):
        resposta = self.client.post(reverse("novo_link"), {"url_destino": "https://exemplo.com.br/x"})
        link = Link.objects.get(url_destino="https://exemplo.com.br/x")
        self.assertRedirects(resposta, reverse("detalhe_link", args=[link.pk]))
        self.assertEqual(len(link.codigo), 7)
        self.assertEqual(link.usuario, self.ana)

    def test_criar_link_com_codigo_personalizado(self):
        self.client.post(reverse("novo_link"), {"url_destino": "https://exemplo.com", "codigo": "natal", "titulo": "Natal"})
        self.assertTrue(Link.objects.filter(codigo="natal", titulo="Natal").exists())

    def test_criar_link_perigoso_e_recusado(self):
        resposta = self.client.post(reverse("novo_link"), {"url_destino": "javascript:alert(1)"})
        self.assertEqual(resposta.status_code, 200)
        self.assertContains(resposta, "bloqueados por segurança")
        self.assertEqual(Link.objects.count(), 1)

    def test_nao_ve_nem_mexe_no_link_dos_outros(self):
        self.client.force_login(self.beto)
        pk = self.link_ana.pk
        self.assertEqual(self.client.get(reverse("detalhe_link", args=[pk])).status_code, 404)
        self.assertEqual(self.client.get(reverse("editar_link", args=[pk])).status_code, 404)
        self.assertEqual(self.client.post(reverse("alternar_link", args=[pk])).status_code, 404)
        self.assertEqual(self.client.post(reverse("excluir_link", args=[pk])).status_code, 404)
        self.assertTrue(Link.objects.filter(pk=pk).exists())

    def test_alternar_ativo(self):
        url = reverse("alternar_link", args=[self.link_ana.pk])
        self.assertEqual(self.client.get(url).status_code, 405)
        self.client.post(url)
        self.link_ana.refresh_from_db()
        self.assertFalse(self.link_ana.ativo)
        self.assertEqual(self.link_ana.situacao, "desativado")

    def test_editar_link(self):
        url = reverse("editar_link", args=[self.link_ana.pk])
        self.client.post(url, {"url_destino": "https://novo.com.br", "titulo": "Novo"})
        self.link_ana.refresh_from_db()
        self.assertEqual(self.link_ana.url_destino, "https://novo.com.br")
        self.assertEqual(self.link_ana.codigo, "da-ana")

    def test_excluir_link(self):
        Clique.objects.create(link=self.link_ana)
        resposta = self.client.post(reverse("excluir_link", args=[self.link_ana.pk]))
        self.assertRedirects(resposta, reverse("painel"))
        self.assertFalse(Link.objects.exists())
        self.assertFalse(Clique.objects.exists())

    def test_detalhe_mostra_estatisticas(self):
        agora = timezone.now()
        Clique.objects.bulk_create(
            [
                Clique(link=self.link_ana, criado_em=agora, pais="BR", referer="https://www.google.com/", user_agent="Mozilla/5.0 (iPhone) Mobile"),
                Clique(link=self.link_ana, criado_em=agora - timedelta(days=2), pais="PT", referer="", user_agent="Mozilla/5.0 (Windows NT 10.0)"),
                Clique(link=self.link_ana, criado_em=agora - timedelta(days=40), pais="BR"),
            ]
        )
        resposta = self.client.get(reverse("detalhe_link", args=[self.link_ana.pk]))
        self.assertContains(resposta, "<svg", html=False)
        self.assertContains(resposta, "Brasil")
        self.assertContains(resposta, "google.com")
        self.assertContains(resposta, "Celular")
        estat = resposta.context["estat"]
        self.assertEqual(estat["total"], 3)
        self.assertEqual(estat["ultimos_30"], 2)
        self.assertEqual(estat["hoje"], 1)


class EstatisticasTests(TestCase):
    def test_serie_tem_30_dias_com_zeros(self):
        usuario = get_user_model().objects.create_user("d", password="x-senha-forte-1")
        link = Link.objects.create(usuario=usuario, codigo="serie", url_destino="https://a.com")
        Clique.objects.create(link=link, criado_em=timezone.now())
        serie = estatisticas.cliques_por_dia(link)
        self.assertEqual(len(serie), 30)
        self.assertEqual(serie[-1][1], 1)
        self.assertEqual(sum(n for _, n in serie), 1)

    def test_grafico_calcula_barras(self):
        hoje = timezone.localdate()
        serie = [(hoje - timedelta(days=29 - i), i % 3) for i in range(30)]
        g = estatisticas.grafico_barras(serie)
        self.assertEqual(len(g["barras"]), 30)
        self.assertEqual(g["maximo"], 2)
        self.assertTrue(all(float(b["h"]) > 0 for b in g["barras"]))
        # Coordenadas nunca podem sair com vírgula decimal (localização pt-BR quebraria o SVG).
        self.assertFalse(any("," in b["x"] or "," in b["y"] for b in g["barras"]))


class SituacaoTests(TestCase):
    def test_expirado(self):
        usuario = get_user_model().objects.create_user("e", password="x-senha-forte-1")
        link = Link(usuario=usuario, codigo="x", url_destino="https://a.com", expira_em=timezone.now() - timedelta(minutes=1))
        self.assertEqual(link.situacao, "expirado")


class SemearTests(TestCase):
    def test_semear_cria_dados_e_e_idempotente(self):
        call_command("semear", verbosity=0)
        demo = get_user_model().objects.get(username="demo")
        self.assertEqual(demo.links.count(), 6)
        total = Clique.objects.count()
        self.assertGreater(total, 100)
        call_command("semear", verbosity=0)
        self.assertEqual(Clique.objects.count(), total)
        call_command("semear", "--limpar", verbosity=0)
        self.assertEqual(demo.links.count(), 6)
