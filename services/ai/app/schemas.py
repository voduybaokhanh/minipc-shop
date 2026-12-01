from typing import Literal

from pydantic import BaseModel, Field

MAX_HISTORY = 10


class HistoryItem(BaseModel):
    role: Literal["user", "assistant"]
    content: str = Field(min_length=1, max_length=2000)


class ChatRequest(BaseModel):
    message: str = Field(min_length=1, max_length=2000)
    history: list[HistoryItem] = Field(default_factory=list, max_length=MAX_HISTORY)


class ProductRef(BaseModel):
    id: str
    name: str
    priceCents: int


class ChatReply(BaseModel):
    reply: str
    products: list[ProductRef]
