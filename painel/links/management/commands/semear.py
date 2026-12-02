"""
Cria dados de demonstração: usuário "demo" e alguns links com cliques fictícios.

    python manage.py semear            # cria só se ainda não existir
    python manage.py semear --limpar   # apaga os dados do demo e recria
"""
import random
from datetime import timedelta

from django.contrib.auth import get_user_model
from django.core.management.base import BaseCommand
from django.db import transaction
from django.utils import timezone

from links.models import Clique, Link

USUARIO = "demo"
SENHA = "demo12345"  # só para demonstração local; troque ou não rode em produção

LINKS = [
    # código, destino, título, peso de cliques, ativo, expira em (dias; negativo = já expirou)
    ("docs-django", "https://docs.djangoproject.com/pt-br/5.2/", "Documentação do Django", 9, True, None),
    ("go-dev", "https://go.dev/doc/", "Documentação do Go", 6, True, None),
    ("postgres", "https://www.postgresql.org/docs/16/index.html", "Manual do PostgreSQL 16", 4, True, 60),
    ("mdn-http", "https://developer.mozilla.org/pt-BR/docs/Web/HTTP/Status/302", "MDN · status 302", 3, True, None),
    ("rascunho", "https://pt.wikipedia.org/wiki/Encurtador_de_URL", "Link pausado", 2, False, None),
    ("promo-antiga", "https://exemplo.com.br/promocao-2025", "Promoção que já acabou", 2, True, -3),
]

REFERERS = [
    ("", 30),
    ("https://www.google.com/", 22),
    ("https://www.instagram.com/", 16),
    ("https://l.facebook.com/l.php", 8),
    ("https://t.co/xYz123", 6),
    ("https://www.linkedin.com/feed/", 8),
    ("https://github.com/pefalne", 6),
    ("https://web.whatsapp.com/", 4),
]
USER_AGENTS = [
    ("Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1", 30),
    ("Mozilla/5.0 (Linux; Android 14; SM-A546E) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36", 28),
    ("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36", 22),
    ("Mozilla/5.0 (Macintosh; Intel Mac OS X 14_6) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15", 10),
    ("Mozilla/5.0 (iPad; CPU OS 17_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.6 Mobile/15E148 Safari/604.1", 5),
    ("Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", 3),
    ("WhatsApp/2.24.25.78 A", 2),
]
PAISES = [("BR", 70), ("PT", 9), ("US", 7), ("", 6), ("AR", 3), ("AO", 2), ("DE", 2), ("JP", 1)]


def _sortear(rng, opcoes):
    valores, pesos = zip(*opcoes)
    return rng.choices(valores, weights=pesos, k=1)[0]


class Command(BaseCommand):
    help = "Cria o usuário demo e links com cliques fictícios para testar o painel."

    def add_arguments(self, parser):
        parser.add_argument("--limpar", action="store_true", help="apaga os links do demo antes de recriar")
        parser.add_argument("--semente", type=int, default=2026, help="semente do gerador aleatório")

    @transaction.atomic
    def handle(self, *args, limpar=False, semente=2026, **opcoes):
        Usuario = get_user_model()
        usuario, criado = Usuario.objects.get_or_create(username=USUARIO, defaults={"first_name": "Demo"})
        if criado:
            usuario.set_password(SENHA)
            usuario.save()
        elif not limpar and usuario.links.exists():
            if opcoes.get("verbosity", 1):
                self.stdout.write("Dados de demonstração já existem (use --limpar para recriar).")
            return
        if limpar:
            usuario.links.all().delete()

        rng = random.Random(semente)
        agora = timezone.now()
        total_cliques = 0
        for codigo, destino, titulo, peso, ativo, dias_expira in LINKS:
            if Link.objects.filter(codigo=codigo).exclude(usuario=usuario).exists():
                self.stdout.write(self.style.WARNING(f"Código “{codigo}” já pertence a outro usuário; pulando."))
                continue
            link = Link.objects.create(
                usuario=usuario,
                codigo=codigo,
                url_destino=destino,
                titulo=titulo,
                ativo=ativo,
                expira_em=agora + timedelta(days=dias_expira) if dias_expira is not None else None,
                criado_em=agora - timedelta(days=35),
            )
            cliques = []
            for dias_atras in range(35):
                # Tendência de alta nos dias recentes + ruído, com fim de semana mais fraco.
                dia = agora - timedelta(days=dias_atras)
                base = peso * (1.6 - dias_atras / 35) * (0.6 if dia.weekday() >= 5 else 1.0)
                if dias_expira is not None and dias_expira < 0 and dias_atras < -dias_expira:
                    base = 0
                if not ativo and dias_atras < 10:
                    base = 0
                for _ in range(max(0, int(rng.gauss(base, base / 3 + 0.5)))):
                    cliques.append(
                        Clique(
                            link=link,
                            criado_em=dia.replace(hour=rng.randint(7, 23), minute=rng.randint(0, 59)) if dias_atras else agora - timedelta(minutes=rng.randint(1, 300)),
                            referer=_sortear(rng, REFERERS),
                            user_agent=_sortear(rng, USER_AGENTS),
                            pais=_sortear(rng, PAISES),
                        )
                    )
            Clique.objects.bulk_create(cliques, batch_size=500)
            total_cliques += len(cliques)

        if not opcoes.get("verbosity", 1):
            return
        self.stdout.write(
            self.style.SUCCESS(
                f"Pronto: usuário “{USUARIO}” (senha “{SENHA}”), {usuario.links.count()} links e {total_cliques} cliques."
            )
        )
