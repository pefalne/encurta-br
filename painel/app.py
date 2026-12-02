"""Entrada da Vercel: a função Python procura uma aplicação WSGI chamada `app`."""
from config.wsgi import application as app  # noqa: F401
