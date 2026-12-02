from django.contrib.auth import views as auth_views
from django.urls import path

from . import views

urlpatterns = [
    path("", views.inicio, name="inicio"),
    path("entrar/", auth_views.LoginView.as_view(redirect_authenticated_user=True), name="entrar"),
    path("sair/", auth_views.LogoutView.as_view(), name="sair"),
    path("cadastro/", views.cadastro, name="cadastro"),
    path("painel/", views.painel, name="painel"),
    path("links/novo/", views.novo_link, name="novo_link"),
    path("links/<int:pk>/", views.detalhe_link, name="detalhe_link"),
    path("links/<int:pk>/editar/", views.editar_link, name="editar_link"),
    path("links/<int:pk>/alternar/", views.alternar_link, name="alternar_link"),
    path("links/<int:pk>/excluir/", views.excluir_link, name="excluir_link"),
    path("saude/", views.saude, name="saude"),
    path("robots.txt", views.robots),
]
